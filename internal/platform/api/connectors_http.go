package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

type connectorDTO struct {
	ID                    string            `json:"id"`
	OwnerID               string            `json:"ownerId"`
	WorkspaceID           string            `json:"workspaceId,omitempty"`
	Type                  string            `json:"type"`
	Provider              string            `json:"provider"`
	Scope                 connector.Scope   `json:"scope"`
	Status                connector.Status  `json:"status"`
	Config                map[string]string `json:"config"`
	CredentialsConfigured []string          `json:"credentialsConfigured"`
	Version               uint64            `json:"version"`
	ArchivedAt            *time.Time        `json:"archivedAt,omitempty"`
	CreatedAt             time.Time         `json:"createdAt"`
	UpdatedAt             time.Time         `json:"updatedAt"`
}

func connectorView(value connector.Connector) connectorDTO {
	secrets := make([]string, 0, len(value.Secrets))
	for key := range value.Secrets {
		secrets = append(secrets, key)
	}

	slices.Sort(secrets)

	return connectorDTO{
		ID:                    value.ID,
		OwnerID:               value.OwnerID,
		WorkspaceID:           value.Workspace,
		Type:                  value.Type,
		Provider:              value.Provider,
		Scope:                 value.Scope,
		Status:                value.Status,
		Config:                value.PublicConfig(),
		CredentialsConfigured: secrets,
		Version:               value.Version,
		ArchivedAt:            value.ArchivedAt,
		CreatedAt:             value.CreatedAt,
		UpdatedAt:             value.UpdatedAt,
	}
}

type connectorWorkspaceQuery struct {
	Workspace string `query:"workspaceId"`
	Archived  bool   `query:"archived"`
}

type connectorInput struct {
	Workspace string            `json:"workspaceId" required:"false"`
	Type      string            `json:"type"`
	Provider  string            `json:"provider"`
	Scope     connector.Scope   `json:"scope"`
	Status    connector.Status  `json:"status"      required:"false"`
	Config    map[string]string `json:"config"      required:"false"`
	Secrets   map[string]string `json:"secrets"     required:"false"`
	Version   uint64            `json:"version"     required:"false"`
}

type connectorIDInput struct {
	ID   string `path:"id"`
	Body struct {
		Version uint64 `json:"version" minimum:"1"`
	}
}

type connectorOutput struct {
	Body connectorDTO
}

type connectorListOutput struct {
	Body []connectorDTO
}

type connectorReencryptOutput struct {
	Body struct {
		Count int `json:"count"`
	}
}

func ConfigureConnectorHTTP(h *Handler, service *connector.Service) {
	h.connectors = service
}

func (h *Handler) registerConnectors(api huma.API) {
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/re-encrypt",
		"reencrypt-connectors",
		h.reencryptConnectors,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors",
		"list-connectors",
		h.listConnectors,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors",
		"create-connector",
		h.createConnector,
	)
	reg(
		api,
		http.MethodPut,
		"/api/v1/connectors/{id}",
		"update-connector",
		h.updateConnector,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/archive",
		"archive-connector",
		func(ctx context.Context, in *connectorIDInput) (*connectorOutput, error) {
			return h.archiveConnector(ctx, in, false)
		},
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/restore",
		"restore-connector",
		func(ctx context.Context, in *connectorIDInput) (*connectorOutput, error) {
			return h.archiveConnector(ctx, in, true)
		},
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/verify",
		"verify-connector",
		h.verifyConnector,
	)
}

func (h *Handler) reencryptConnectors(
	ctx context.Context,
	in *connectorWorkspaceQuery,
) (*connectorReencryptOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	count, err := h.connectors.Reencrypt(ctx, owner, in.Workspace)
	if err != nil {
		return nil, connectorProblem(err)
	}

	output := &connectorReencryptOutput{}
	output.Body.Count = count

	return output, nil
}

func (h *Handler) listConnectors(
	ctx context.Context,
	in *connectorWorkspaceQuery,
) (*connectorListOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.connectors.List(ctx, owner, in.Workspace, in.Archived)
	if err != nil {
		return nil, connectorProblem(err)
	}

	result := make([]connectorDTO, 0, len(values))
	for _, value := range values {
		result = append(result, connectorView(value))
	}

	return &connectorListOutput{Body: result}, nil
}

func (h *Handler) createConnector(
	ctx context.Context,
	in *struct{ Body connectorInput },
) (*connectorOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err := h.validateConnectorProviderConfig(in.Body.Provider, in.Body.Config); err != nil {
		return nil, connectorProblem(err)
	}

	value, err := h.connectors.Create(
		ctx,
		owner,
		in.Body.Workspace,
		in.Body.Type,
		in.Body.Provider,
		in.Body.Scope,
		in.Body.Config,
		in.Body.Secrets,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	// The first connector is intentionally created pending. Provider adapters
	// activate it after validating their credentials, rather than trusting a
	// client-supplied status.
	return &connectorOutput{Body: connectorView(value)}, nil
}

func (h *Handler) updateConnector(
	ctx context.Context,
	in *struct {
		ID   string `path:"id"`
		Body connectorInput
	},
) (*connectorOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err := h.validateConnectorProviderConfig(in.Body.Provider, in.Body.Config); err != nil {
		return nil, connectorProblem(err)
	}

	value, err := h.connectors.Update(
		ctx,
		owner,
		in.ID,
		in.Body.Version,
		in.Body.Workspace,
		in.Body.Type,
		in.Body.Provider,
		in.Body.Scope,
		in.Body.Status,
		in.Body.Config,
		in.Body.Secrets,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &connectorOutput{Body: connectorView(value)}, nil
}

func (h *Handler) validateConnectorProviderConfig(
	provider string,
	config map[string]string,
) error {
	if provider != githubProvider {
		return nil
	}

	if config["callbackUrl"] == "" {
		return nil
	}

	if !validGitHubCallbackPath(config["callbackUrl"]) {
		return message.GitHubCallbackPath.As(connector.ErrInvalid)
	}

	current := h.settings.Current()
	if current == nil || !validGitHubCallbackForRuntime(
		config["callbackUrl"],
		current.State.Settings.AppDomain,
	) {
		return message.GitHubCallbackDomain.As(connector.ErrInvalid)
	}

	return nil
}

func (h *Handler) archiveConnector(
	ctx context.Context,
	in *connectorIDInput,
	restore bool,
) (*connectorOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	value, err := h.connectors.Archive(
		ctx,
		owner,
		in.ID,
		in.Body.Version,
		restore,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &connectorOutput{Body: connectorView(value)}, nil
}

func (h *Handler) verifyConnector(
	ctx context.Context,
	in *struct {
		ID string `path:"id"`
	},
) (*connectorOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	value, err := h.connectors.Verify(ctx, owner, in.ID)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &connectorOutput{Body: connectorView(value)}, nil
}

func connectorProblem(err error) error {
	switch {
	case errors.Is(err, connector.ErrNotFound), errors.Is(err, domain.ErrNotFound):
		return httpproblem.New(http.StatusNotFound, message.ConnectorNotFound)
	case errors.Is(err, connector.ErrConflict), errors.Is(err, domain.ErrConflict):
		return httpproblem.New(http.StatusConflict, message.ConnectorConflict)
	case errors.Is(err, connector.ErrInvalid), errors.Is(err, domain.ErrInvalid):
		return httpproblem.From(http.StatusUnprocessableEntity, connectorInvalid(err), err)
	case errors.Is(err, connector.ErrSecretEncryptionUnavailable):
		return httpproblem.New(http.StatusServiceUnavailable, message.ConnectorKeyMissing)
	default:
		return httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}
}

// connectorInvalid keeps the text of a coded error. The others are technical.
func connectorInvalid(err error) error {
	if message.DetailOf(err).Code == "" {
		return message.ConnectorInvalid.New()
	}

	return err
}

func cloneStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(value))
	for key, item := range value {
		result[key] = item
	}

	return result
}
