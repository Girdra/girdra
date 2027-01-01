package api

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/domain"
)

type organizationItemCompleteInput struct {
	ID   string `path:"id"`
	Body struct {
		Version    uint64    `json:"version" minimum:"1"`
		OccurredAt time.Time `json:"occurredAt" format:"date-time"`
	}
}

type organizationItemCompleteOutput struct {
	Body organizationItemBody
}

func (h *Handler) completeOrganizationItem(
	ctx context.Context,
	in *organizationItemCompleteInput,
) (*organizationItemCompleteOutput, error) {
	if h.itemCompletion == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if in.Body.OccurredAt.IsZero() || in.Body.OccurredAt.Location() != time.UTC {
		return nil, problem(domain.ErrInvalid)
	}

	_, scope, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionEdit)
	if err != nil {
		return nil, problem(err)
	}

	updated, err := h.itemCompletion.Complete(
		ctx, owner, in.ID, in.Body.Version, in.Body.OccurredAt,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationItemCompleteOutput{Body: presentItem(scope, updated)}, nil
}
