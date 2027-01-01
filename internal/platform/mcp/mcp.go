package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/listtransfer"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/option"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	sharedtools "go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
)

type (
	tokenKey    struct{}
	settingsKey struct{}
)

func WithToken(r *http.Request, t mcpauth.Token) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), tokenKey{}, t))
}

func WithSettingsSnapshot(
	r *http.Request,
	snapshot *settings.Snapshot,
) *http.Request {
	return r.WithContext(
		context.WithValue(r.Context(), settingsKey{}, snapshot),
	)
}

func require(ctx context.Context, scope string) error {
	t, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || !mcpauth.HasScope(t, scope) {
		return fmt.Errorf("scope %s required", scope)
	}

	return nil
}

const (
	maxMCPAttachmentSize = 10 << 20
	auditOutcomeSuccess  = "success"
	auditOutcomeFailure  = "failure"
)

type Services struct {
	options *option.Service

	attachments *attachment.Service

	productivity              *productivity.Service
	productivityConfiguration *productivity.ConfigurationService
	organization              *productivity.OrganizationService
	recurrences               *recurrence.Service
	itemCompletion            *itemcompletion.Service
	notifications             *notification.Service
	securityAudit             *securityaudit.Service

	server          *sdk.Server
	runtime         *settings.Controller
	mu              sync.Mutex
	streamable      http.Handler
	registeredTools map[string]registeredTool
	catalogOnce     sync.Once
	importFetcher   *listtransfer.Fetcher
}

func NewCutoverRuntime(
	options *option.Service,
	attachments *attachment.Service,
	notifications *notification.Service,
	runtime *settings.Controller,
	audit *securityaudit.Service,
) *Services {
	s := &Services{
		options:         options,
		attachments:     attachments,
		notifications:   notifications,
		runtime:         runtime,
		securityAudit:   audit,
		registeredTools: map[string]registeredTool{},
	}
	s.server = newServer()
	s.optionTools()
	s.attachmentTools()
	s.WithNotifications(notifications)

	return s
}

func newServer() *sdk.Server {
	return sdk.NewServer(
		&sdk.Implementation{Name: "girdra", Version: "1.0.0"},
		&sdk.ServerOptions{
			// The tool list depends on the token's scopes: no shared cache.
			SetCacheable: func(_ context.Context, _ sdk.Request, c *sdk.Cacheable) {
				c.CacheScope = "private"
			},
		},
	)
}

func (s *Services) WithNotifications(value *notification.Service) *Services {
	s.notifications = value
	s.notificationTools()

	return s
}

func (s *Services) WithSecurityAudit(value *securityaudit.Service) *Services {
	s.securityAudit = value

	return s
}

// WithSharedTools exposes the same allow-list used by HTTP and workflows over MCP.
func (s *Services) WithSharedTools(registry sharedtools.Registry) *Services {
	for _, contract := range registry.Catalog() {
		definition := contract
		sdk.AddTool[map[string]any, map[string]any](
			s.server,
			&sdk.Tool{Name: definition.Name, Description: definition.Description},
			func(ctx context.Context, _ *sdk.CallToolRequest, input map[string]any) (*sdk.CallToolResult, map[string]any, error) {
				value, err := s.invokeSharedTool(ctx, definition, input, registry)

				return nil, value, err
			},
		)
	}

	return s
}

func (s *Services) invokeSharedTool(
	ctx context.Context,
	definition sharedtools.Contract,
	input map[string]any,
	registry sharedtools.Registry,
) (map[string]any, error) {
	if err := require(ctx, definition.Scope); err != nil {
		return nil, err
	}

	token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok {
		return nil, errors.New("MCP session required")
	}

	if s.organization == nil {
		return nil, errors.New("space validation is not available")
	}

	workspace, _ := input["workspaceId"].(string)
	if _, err := s.organization.GetSpace(ctx, token.Subject, workspace); err != nil {
		return nil, errors.New("space not found or not accessible")
	}

	idempotencyKey, _ := input["idempotencyKey"].(string)
	parameters, _ := input["parameters"].(map[string]any)

	isWrite := definition.Scope == mcpauth.ScopeWrite
	if isWrite {
		if err := s.recordToolAudit(ctx, definition.Name, "started"); err != nil {
			return nil, err
		}
	}

	result, err := registry.Invoke(ctx, definition.Name, workflow.ToolRequest{
		OwnerID: token.Subject, WorkspaceID: workspace,
		WorkflowID: "tool:" + definition.Name, OccurrenceKey: idempotencyKey,
		IdempotencyKey: idempotencyKey, Parameters: parameters,
	})

	if isWrite {
		outcome := auditOutcomeSuccess
		if err != nil {
			outcome = auditOutcomeFailure
		}

		_ = s.recordToolAudit(ctx, definition.Name, outcome)
	}

	if err != nil {
		return nil, err
	}

	value, ok := result.(map[string]any)
	if !ok {
		value = map[string]any{"result": result}
	}

	return value, nil
}

func (s *Services) WithProductivity(value *productivity.Service) *Services {
	s.productivity = value
	s.productivityTools()

	return s
}

func (s *Services) WithProductivityConfiguration(value *productivity.ConfigurationService) *Services {
	s.productivityConfiguration = value
	s.productivityConfigurationTools()

	return s
}

// WithImportHosts lets girdra_import_list download a bundle from these hosts. Call it before WithOrganization.
func (s *Services) WithImportHosts(hosts []string) *Services {
	s.importFetcher = listtransfer.NewFetcher(hosts)

	return s
}

func (s *Services) WithOrganization(value *productivity.OrganizationService) *Services {
	s.organization = value
	s.organizationTools()
	s.listImportTools()

	return s
}

func (s *Services) WithRecurrence(value *recurrence.Service) *Services {
	s.recurrences = value
	s.recurrenceTools()

	return s
}

func (s *Services) WithItemCompletion(value *itemcompletion.Service) *Services {
	s.itemCompletion = value
	s.itemCompletionTools()

	return s
}

// stream serves the transport without protocol sessions, which the 2026-07-28
// revision requires. Earlier revisions keep working: each request stands alone
// and the access token carries the caller's identity and scopes.
func (s *Services) stream() http.Handler {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.streamable == nil {
		s.streamable = sdk.NewStreamableHTTPHandler(
			func(*http.Request) *sdk.Server { return s.server },
			&sdk.StreamableHTTPOptions{JSONResponse: true, Stateless: true},
		)
	}

	return s.streamable
}

func (s *Services) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.catalogOnce.Do(s.installAggregateTools)

		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		s.serveFilteredToolList(w, r, s.stream())
	})
}

type out struct {
	Data any `json:"data"`
}

func annotations(readOnly, destructive bool) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{
		ReadOnlyHint:    readOnly,
		DestructiveHint: new(destructive),
		OpenWorldHint:   new(false),
	}
}

func ownerScopedContext(ctx context.Context, scope string) (context.Context, error) {
	if err := require(ctx, scope); err != nil {
		return nil, err
	}

	if token, ok := ctx.Value(tokenKey{}).(mcpauth.Token); ok && token.Subject != "" {
		ctx = ownerscope.WithOwner(ctx, token.Subject)
	}

	return ctx, nil
}

func add[In any](
	s *Services,
	name, desc, scope string,
	readOnly, destructive bool,
	fn func(context.Context, In) (any, error),
) {
	inputSchema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Errorf("MCP schema %s: %w", name, err))
	}

	s.registerTool(registeredTool{
		name: name, description: desc, destructive: destructive,
		readOnly: readOnly, inputSchema: inputSchema,
		invoke: func(ctx context.Context, _ *sdk.CallToolRequest, raw json.RawMessage) (any, error) {
			var input In
			if err := json.Unmarshal(raw, &input); err != nil {
				return nil, fmt.Errorf("invalid arguments for %s: %w", name, err)
			}

			scoped, err := ownerScopedContext(ctx, scope)
			if err != nil {
				return nil, err
			}

			if !readOnly {
				if err := s.recordToolAudit(scoped, name, "started"); err != nil {
					return nil, err
				}
			}

			value, err := fn(scoped, input)

			if !readOnly {
				outcome := auditOutcomeSuccess
				if err != nil {
					outcome = auditOutcomeFailure
				}

				_ = s.recordToolAudit(scoped, name, outcome)
			}

			return value, err
		},
	})

	sdk.AddTool(
		s.server,
		&sdk.Tool{
			Name:        name,
			Description: desc,
			Annotations: annotations(readOnly, destructive),
		},
		func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, out, error) {
			scoped, err := ownerScopedContext(ctx, scope)
			if err != nil {
				return nil, out{}, err
			}

			if !readOnly {
				if err := s.recordToolAudit(scoped, name, "started"); err != nil {
					return nil, out{}, err
				}
			}

			v, err := fn(scoped, in)

			if !readOnly {
				outcome := auditOutcomeSuccess
				if err != nil {
					outcome = auditOutcomeFailure
				}

				_ = s.recordToolAudit(scoped, name, outcome)
			}

			return nil, out{v}, err
		},
	)
}

func addWithToolResult[In any](
	s *Services,
	name, desc, scope string,
	readOnly, destructive bool,
	fn func(context.Context, *sdk.CallToolRequest, In) (*sdk.CallToolResult, out, error),
) {
	sdk.AddTool[In, out](
		s.server,
		&sdk.Tool{
			Name:        name,
			Description: desc,
			Annotations: annotations(readOnly, destructive),
		},
		func(
			ctx context.Context,
			request *sdk.CallToolRequest,
			in In,
		) (*sdk.CallToolResult, out, error) {
			scoped, err := ownerScopedContext(ctx, scope)
			if err != nil {
				return nil, out{}, err
			}

			if !readOnly {
				if err := s.recordToolAudit(scoped, name, "started"); err != nil {
					return nil, out{}, err
				}
			}

			result, output, err := fn(scoped, request, in)

			if !readOnly {
				outcome := auditOutcomeSuccess
				if err != nil {
					outcome = auditOutcomeFailure
				}

				_ = s.recordToolAudit(scoped, name, outcome)
			}

			return result, output, err
		},
	)
}

func (s *Services) recordToolAudit(ctx context.Context, name, outcome string) error {
	if s.securityAudit == nil {
		return errors.New("the MCP audit log is not configured")
	}

	token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || token.Subject == "" {
		return errors.New("unauthenticated MCP audit context")
	}

	auditCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	return s.securityAudit.Record(
		auditCtx, token.Subject, "mcp:"+token.ClientID, "mcp.write", name, outcome,
	)
}
