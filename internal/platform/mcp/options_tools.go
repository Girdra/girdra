package mcp

import (
	"context"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/option"
)

type listOptionsIn struct {
	Type   string `json:"type,omitempty"`
	Active *bool  `json:"active,omitempty"`
}
type optionCreateIn struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Order int    `json:"order"`
}
type optionUpdateIn struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Label   string `json:"label"`
	Order   int    `json:"order"`
	Version uint64 `json:"version"`
}

// optionTools registers the reference option tools.
func (s *Services) optionTools() {
	add(
		s,
		"girdra_list_options",
		"List the options of Girdra.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in listOptionsIn) (any, error) {
			return s.options.List(
				ctx,
				option.Filter{Type: in.Type, Active: in.Active},
			)
		},
	)
	add(
		s,
		"girdra_get_option",
		"Read an option.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in idIn) (any, error) { return s.options.Get(ctx, in.ID) },
	)
	add(
		s,
		"girdra_create_option",
		"Create an option.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in optionCreateIn) (any, error) {
			return s.options.Create(ctx, in.Type, in.Label, in.Order)
		},
	)
	add(
		s,
		"girdra_update_option",
		"Update an option with a version check.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in optionUpdateIn) (any, error) {
			return s.options.Update(
				ctx,
				option.Option{
					ID:      in.ID,
					Type:    in.Type,
					Label:   in.Label,
					Order:   in.Order,
					Version: in.Version,
				},
			)
		},
	)
	add(
		s,
		"girdra_archive_option",
		"Archive an option.",
		mcpauth.ScopeWrite,
		false,
		true,
		func(ctx context.Context, in versionIn) (any, error) { return s.options.Archive(ctx, in.ID, in.Version) },
	)
	add(
		s,
		"girdra_restore_option",
		"Restore an option.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in versionIn) (any, error) { return s.options.Restore(ctx, in.ID, in.Version) },
	)
}
