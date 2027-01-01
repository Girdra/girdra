package api

import (
	"context"
	"strings"

	"go.girdra.dev/girdra/internal/domain"

	"go.girdra.dev/girdra/internal/productivity"
)

type itemLinksQuery struct {
	ItemID string `path:"id"`
}

type itemLinkCreateInput struct {
	ItemID string `path:"id"`
	Body   struct {
		TargetItemID string                    `json:"targetItemId,omitempty"`
		Kind         productivity.ItemLinkKind `json:"kind"`
		URL          string                    `json:"url,omitempty"`
		Title        string                    `json:"title,omitempty"`
		Inverse      bool                      `json:"inverse,omitempty"`
	}
}

type itemLinkUpdateInput struct {
	ItemID string `path:"id"`
	LinkID string `path:"linkId"`
	Body   struct {
		TargetItemID string                    `json:"targetItemId,omitempty"`
		Kind         productivity.ItemLinkKind `json:"kind"`
		URL          string                    `json:"url,omitempty"`
		Title        string                    `json:"title,omitempty"`
		Inverse      bool                      `json:"inverse,omitempty"`
		Version      uint64                    `json:"version"`
	}
}

type itemLinkArchiveInput struct {
	ItemID string `path:"id"`
	LinkID string `path:"linkId"`
	Body   struct {
		Version uint64 `json:"version"`
	}
}

func (h *Handler) listItemLinks(
	ctx context.Context, in *itemLinksQuery,
) (*organizationListOutput[[]productivity.ItemLink], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	links, err := h.organization.ListItemLinks(ctx, owner, in.ItemID)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[[]productivity.ItemLink]{Body: links}, nil
}

func (h *Handler) listItemLinkHistory(
	ctx context.Context, in *itemLinksQuery,
) (*organizationListOutput[[]productivity.ItemLinkHistory], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	history, err := h.organization.ListItemLinkHistory(ctx, owner, in.ItemID)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[[]productivity.ItemLinkHistory]{Body: history}, nil
}

func (h *Handler) createItemLink(
	ctx context.Context, in *itemLinkCreateInput,
) (*organizationListOutput[productivity.ItemLink], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	link, err := h.organization.CreateItemLink(ctx, owner, in.ItemID, productivity.ItemLink{
		TargetItemID: in.Body.TargetItemID, Kind: in.Body.Kind, URL: in.Body.URL,
		Title: in.Body.Title, Inverse: in.Body.Inverse,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemLink]{Body: link}, nil
}

func (h *Handler) updateItemLink(
	ctx context.Context, in *itemLinkUpdateInput,
) (*organizationListOutput[productivity.ItemLink], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	link, err := h.organization.UpdateItemLink(ctx, owner, in.ItemID, in.LinkID, productivity.ItemLink{
		TargetItemID: in.Body.TargetItemID, Kind: in.Body.Kind, URL: in.Body.URL,
		Title: in.Body.Title, Inverse: in.Body.Inverse,
	}, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemLink]{Body: link}, nil
}

func (h *Handler) archiveItemLink(
	ctx context.Context, in *itemLinkArchiveInput,
) (*organizationListOutput[productivity.ItemLink], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	link, err := h.organization.ArchiveItemLink(ctx, owner, in.ItemID, in.LinkID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemLink]{Body: link}, nil
}

type itemLinkBadgesInput struct {
	ListID  string `query:"listId"`
	ItemIDs string `query:"itemIds"`
}

func (h *Handler) listItemLinkBadges(
	ctx context.Context, in *itemLinkBadgesInput,
) (*organizationListOutput[map[string]productivity.ItemLinkBadge], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if strings.TrimSpace(in.ItemIDs) == "" || len(in.ItemIDs) > 16*1024 {
		return nil, problem(domain.ErrInvalid)
	}

	badges, err := h.organization.ListItemLinkBadges(ctx, owner, in.ListID, strings.Split(in.ItemIDs, ","))
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[map[string]productivity.ItemLinkBadge]{Body: badges}, nil
}
