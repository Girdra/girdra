package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
)

type toolInvocationBody struct {
	Name           string         `json:"name"           minLength:"1"`
	WorkspaceID    string         `json:"workspaceId"    minLength:"1"`
	IdempotencyKey string         `json:"idempotencyKey" minLength:"1"`
	Parameters     map[string]any `json:"parameters"`
}

type toolInvocationInput struct {
	Body toolInvocationBody
}

type toolInvocationOutput struct {
	Body any
}
type toolCatalogOutput struct {
	Body []tools.Contract
}

func (h *Handler) registerTools(api huma.API) {
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/api/v1/tools/catalog", OperationID: "list-tools",
		Summary: "List the tools and their contracts", DefaultStatus: http.StatusOK,
		Tags: []string{"Tools"},
	}, func(context.Context, *struct{}) (*toolCatalogOutput, error) {
		return &toolCatalogOutput{Body: h.tools.Catalog()}, nil
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/api/v1/tools", OperationID: "invoke-tool",
		Summary: "Run a registered tool", DefaultStatus: http.StatusOK,
		Tags: []string{"Tools"},
	}, h.invokeTool)
}

func (h *Handler) invokeTool(ctx context.Context, input *toolInvocationInput) (*toolInvocationOutput, error) {
	if strings.TrimSpace(input.Body.WorkspaceID) == "" || strings.TrimSpace(input.Body.IdempotencyKey) == "" {
		return nil, httpproblem.New(http.StatusBadRequest, message.ToolInputRequired)
	}

	ownerID, err := h.currentUserID()
	if err != nil {
		return nil, httpproblem.New(http.StatusUnauthorized, message.Unauthenticated)
	}

	contract, ok := h.tools.Contract(input.Body.Name)
	if !ok {
		return nil, httpproblem.New(http.StatusNotFound, message.ToolUnknown)
	}

	if !auth.HasScope(ctx, contract.Scope) {
		return nil, httpproblem.New(http.StatusForbidden, message.ToolForbidden)
	}

	if h.toolWorkspaces == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.Unavailable)
	}

	if _, err := h.toolWorkspaces.GetSpace(ctx, ownerID, input.Body.WorkspaceID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, httpproblem.New(http.StatusNotFound, message.SpaceNotFound)
		}

		return nil, httpproblem.New(http.StatusBadRequest, message.SpaceUnavailable)
	}

	result, err := h.tools.Invoke(ctx, input.Body.Name, workflow.ToolRequest{
		OwnerID: ownerID, WorkspaceID: input.Body.WorkspaceID,
		WorkflowID: "tool:" + input.Body.Name, OccurrenceKey: input.Body.IdempotencyKey,
		IdempotencyKey: input.Body.IdempotencyKey, ActionIndex: 0,
		Parameters: input.Body.Parameters,
	})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, httpproblem.New(http.StatusRequestTimeout, message.RequestCanceled)
		case errors.Is(err, domain.ErrConflict), strings.Contains(strings.ToLower(err.Error()), "version conflict"):
			return nil, httpproblem.New(http.StatusConflict, message.Conflict)
		case errors.Is(err, domain.ErrNotFound):
			return nil, httpproblem.New(http.StatusNotFound, message.NotFound)
		default:
			return nil, httpproblem.New(http.StatusBadRequest, message.ToolFailed)
		}
	}

	return &toolInvocationOutput{Body: result}, nil
}
