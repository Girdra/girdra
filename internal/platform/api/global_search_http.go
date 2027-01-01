package api

import (
	"context"
	"strings"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/domain"
)

type globalSearchInput struct {
	Query           string `query:"q"               maxLength:"200"`
	ListID          string `query:"listId"`
	Type            string `query:"type"`
	Status          string `query:"status"`
	IncludeArchived string `query:"includeArchived"                 enum:"true,false"`
}

type globalSearchResult struct {
	Item      organizationItemBody `json:"item"`
	Excerpt   string               `json:"excerpt"`
	Highlight string               `json:"highlight"`
}

type globalSearchOutput struct {
	Body []globalSearchResult
}

func (h *Handler) globalSearchItems(
	ctx context.Context,
	in *globalSearchInput,
) (*globalSearchOutput, error) {
	if h.globalSearch == nil {
		return nil, problem(domain.ErrInvalid)
	}

	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	if in.Type == "resource" {
		return nil, problem(domain.ErrInvalid)
	}

	query := strings.TrimSpace(in.Query)
	if len(query) > 200 {
		return nil, problem(domain.ErrInvalid)
	}

	if query == "" {
		return &globalSearchOutput{Body: []globalSearchResult{}}, nil
	}

	results, err := h.globalSearch.SearchItems(
		ctx, owner, query, in.ListID, in.Type, in.Status, in.IncludeArchived == "true",
	)
	if err != nil {
		return nil, problem(err)
	}

	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	body := make([]globalSearchResult, 0, len(results))

	for _, result := range results {
		// Path rows are not search results: only what is shared is found.
		if scope.ItemPermission(result.Item) == access.PermissionNone {
			continue
		}

		body = append(body, globalSearchResult{
			Item: presentItem(scope, result.Item), Excerpt: result.Excerpt,
			Highlight: result.Highlight,
		})
	}

	return &globalSearchOutput{Body: body}, nil
}
