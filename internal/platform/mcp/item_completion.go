package mcp

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
)

type itemCompleteMCP struct {
	ItemID     string    `json:"itemId"`
	Version    uint64    `json:"version"`
	OccurredAt time.Time `json:"occurredAt"`
}

func (s *Services) itemCompletionTools() {
	if s.itemCompletion == nil {
		return
	}

	add(
		s,
		"girdra_complete_item",
		"Complete an item and apply its recurrence rule, if it has one.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in itemCompleteMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			if in.OccurredAt.IsZero() || in.OccurredAt.Location() != time.UTC {
				return nil, domain.ErrInvalid
			}

			return s.itemCompletion.Complete(ctx, owner, in.ItemID, in.Version, in.OccurredAt)
		},
	)
}
