package api

import (
	"context"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/productivity"
)

type itemCommentsQuery struct {
	ItemID   string `path:"id"`
	Query    string `          query:"q"        maxLength:"200"`
	Archived bool   `          query:"archived"`
	Cursor   string `          query:"cursor"   maxLength:"1024"`
	Limit    int    `          query:"limit"                     minimum:"1" maximum:"100" required:"false"`
}

type itemCommentCreateInput struct {
	ItemID string `path:"id"`
	Body   struct {
		Body string `json:"body" minLength:"1" maxLength:"20000"`
		// Visibility is the thread: internal (default) or public.
		Visibility string `json:"visibility" enum:"internal,public" required:"false"`
		ParentID   string `json:"parentId"   maxLength:"100"        required:"false"`
	}
}

type itemCommentUpdateInput struct {
	ItemID    string `path:"id"`
	CommentID string `path:"commentId"`
	Body      struct {
		Body    string `json:"body" minLength:"1" maxLength:"20000"`
		Version uint64 `json:"version"`
	}
}

type itemCommentArchiveInput struct {
	ItemID    string `path:"id"`
	CommentID string `path:"commentId"`
	Body      struct {
		Version uint64 `json:"version"`
	}
}

func (h *Handler) listItemComments(
	ctx context.Context,
	in *itemCommentsQuery,
) (*organizationListOutput[productivity.ItemCommentPage], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if _, _, err = h.requireItemPermission(ctx, owner, in.ItemID, access.PermissionRead); err != nil {
		return nil, problem(err)
	}

	comments, err := h.organization.SearchItemComments(
		ctx, owner, in.ItemID, in.Query, in.Archived, in.Cursor, in.Limit,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemCommentPage]{Body: comments}, nil
}

func (h *Handler) createItemComment(
	ctx context.Context,
	in *itemCommentCreateInput,
) (*organizationListOutput[productivity.ItemComment], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if _, _, err = h.requireItemPermission(ctx, owner, in.ItemID, access.PermissionEdit); err != nil {
		return nil, problem(err)
	}

	comment, err := h.organization.CreateThreadComment(
		ctx, owner, in.ItemID, in.Body.Body, productivity.CommentVisibility(in.Body.Visibility), in.Body.ParentID,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemComment]{Body: comment}, nil
}

func (h *Handler) updateItemComment(
	ctx context.Context,
	in *itemCommentUpdateInput,
) (*organizationListOutput[productivity.ItemComment], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	comment, err := h.organization.UpdateItemComment(
		ctx, owner, in.ItemID, in.CommentID, in.Body.Body, in.Body.Version,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemComment]{Body: comment}, nil
}

func (h *Handler) archiveItemComment(
	ctx context.Context,
	in *itemCommentArchiveInput,
) (*organizationListOutput[productivity.ItemComment], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	comment, err := h.organization.ArchiveItemComment(
		ctx, owner, in.ItemID, in.CommentID, in.Body.Version, false,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemComment]{Body: comment}, nil
}

func (h *Handler) restoreItemComment(
	ctx context.Context,
	in *itemCommentArchiveInput,
) (*organizationListOutput[productivity.ItemComment], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	comment, err := h.organization.ArchiveItemComment(
		ctx, owner, in.ItemID, in.CommentID, in.Body.Version, true,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ItemComment]{Body: comment}, nil
}
