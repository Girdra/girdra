package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/auth"
	"girdra.dev/girdra/internal/tools"
	"girdra.dev/girdra/internal/workflow"
	"github.com/danielgtaylor/huma/v2"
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
		Summary: "Lister les outils et leurs contrats", DefaultStatus: http.StatusOK,
		Tags: []string{"Tools"},
	}, func(context.Context, *struct{}) (*toolCatalogOutput, error) {
		return &toolCatalogOutput{Body: h.tools.Catalog()}, nil
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/api/v1/tools", OperationID: "invoke-tool",
		Summary: "Exécuter un outil enregistré", DefaultStatus: http.StatusOK,
		Tags: []string{"Tools"},
	}, h.invokeTool)
}

func (h *Handler) invokeTool(ctx context.Context, input *toolInvocationInput) (*toolInvocationOutput, error) {
	if strings.TrimSpace(input.Body.WorkspaceID) == "" || strings.TrimSpace(input.Body.IdempotencyKey) == "" {
		return nil, huma.Error400BadRequest("L’espace de travail et la clé d’idempotence sont requis.")
	}

	ownerID, err := h.currentUserID()
	if err != nil {
		return nil, huma.Error401Unauthorized("Utilisateur authentifié introuvable.")
	}

	contract, ok := h.tools.Contract(input.Body.Name)
	if !ok {
		return nil, huma.Error404NotFound("Outil inconnu.")
	}

	if !auth.HasScope(ctx, contract.Scope) {
		return nil, huma.Error403Forbidden("L’autorisation requise pour cet outil est absente.")
	}

	if h.toolWorkspaces == nil {
		return nil, huma.Error503ServiceUnavailable("La validation de l’espace de travail est indisponible.")
	}

	if _, err := h.toolWorkspaces.GetSpace(ctx, ownerID, input.Body.WorkspaceID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, huma.Error404NotFound("Espace de travail introuvable.")
		}

		return nil, huma.Error400BadRequest("L’espace de travail n’est pas accessible.")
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
			return nil, huma.Error408RequestTimeout("La requête a été interrompue.")
		case errors.Is(err, domain.ErrConflict), strings.Contains(strings.ToLower(err.Error()), "version conflict"):
			return nil, huma.Error409Conflict("La version a changé. Rechargez la ressource avant de réessayer.")
		case errors.Is(err, domain.ErrNotFound):
			return nil, huma.Error404NotFound("Ressource introuvable.")
		default:
			return nil, huma.Error400BadRequest(
				"Les données de l’opération sont invalides ou la ressource n’est pas accessible.",
			)
		}
	}

	return &toolInvocationOutput{Body: result}, nil
}
