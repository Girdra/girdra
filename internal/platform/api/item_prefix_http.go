package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"go.girdra.dev/girdra/internal/domain"
)

type itemPrefixInput struct {
	Body struct {
		Prefix string `json:"prefix"`
	}
}

type itemPrefixesOutput struct {
	Body []string
}

func (h *Handler) listItemPrefixes(ctx context.Context, _ *struct{}) (*itemPrefixesOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	prefixes, err := h.organization.ListItemPrefixes(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	return &itemPrefixesOutput{Body: prefixes}, nil
}

func (h *Handler) createItemPrefix(ctx context.Context, in *itemPrefixInput) (*itemPrefixesOutput, error) {
	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	if !scope.Full() {
		return nil, problem(domain.ErrForbidden)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if err = h.organization.CreateItemPrefix(ctx, owner, in.Body.Prefix); err != nil {
		return nil, problem(err)
	}

	return h.listItemPrefixes(ctx, nil)
}

func registerItemPrefixes(api huma.API, h *Handler) {
	reg(api, http.MethodGet, "/api/v1/item-prefixes", "list-item-prefixes", h.listItemPrefixes)
	reg(api, http.MethodPost, "/api/v1/item-prefixes", "create-item-prefix", h.createItemPrefix)
}
