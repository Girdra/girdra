package mcp

import (
	"context"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/notification"
)

type notificationIDIn struct {
	ID string `json:"id" jsonschema:"ID of the notification"`
}

type notificationSnoozeIn struct {
	ID    string `json:"id"    jsonschema:"ID of the notification"`
	Until string `json:"until" jsonschema:"RFC 3339 date when the notification comes back"`
}

type notificationListIn struct {
	WorkspaceID string `json:"workspaceId,omitempty"`
	Tab         string `json:"tab,omitempty"         jsonschema:"primary,other,later,cleared,all"`
}

type inboxPreferencesIn struct {
	WorkspaceID   string   `json:"workspaceId"             jsonschema:"ID of the space"`
	Version       int64    `json:"version,omitempty"       jsonschema:"version expected by the update"`
	PrimaryEvents []string `json:"primaryEvents,omitempty"`
	Sort          string   `json:"sort,omitempty"`
	GroupBy       string   `json:"groupBy,omitempty"`
	ShowAll       *bool    `json:"showAll,omitempty"`
	OpenMode      string   `json:"openMode,omitempty"`
}

func (s *Services) notificationTools() {
	add(
		s,
		"girdra_get_inbox_preferences",
		"Read the inbox preferences of the owner in a space.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in inboxPreferencesIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox not available")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("MCP user not found")
			}

			return s.notifications.GetPreferences(ctx, token.Subject, in.WorkspaceID)
		},
	)
	add(
		s,
		"girdra_update_inbox_preferences",
		"Update the inbox preferences with a version check.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in inboxPreferencesIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox not available")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("MCP user not found")
			}

			if in.ShowAll == nil {
				return nil, fmt.Errorf("showAll is required")
			}

			return s.notifications.UpdatePreferences(ctx, notification.UserPreferences{
				UserID: token.Subject, WorkspaceID: in.WorkspaceID, PrimaryEvents: in.PrimaryEvents,
				Sort: in.Sort, GroupBy: in.GroupBy, ShowAll: *in.ShowAll, OpenMode: in.OpenMode,
			}, in.Version)
		},
	)
	add(
		s,
		"girdra_list_notifications",
		"List the notifications of the current MCP user.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in notificationListIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox not available")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("MCP user not found")
			}

			return s.notifications.List(ctx, token.Subject, notification.Filter{
				IncludeArchived: in.Tab == "cleared" || in.Tab == "all",
				ArchivedOnly:    in.Tab == "cleared", Category: in.Tab, WorkspaceID: in.WorkspaceID,
			})
		},
	)
	add(s, "girdra_mark_notification_read", "Mark a notification as read.", mcpauth.ScopeWrite, false, false,
		func(ctx context.Context, in notificationIDIn) (any, error) {
			return nil, s.notificationAction(
				ctx,
				in.ID,
				func(user string) error { return s.notifications.MarkRead(ctx, user, in.ID) },
			)
		})
	add(
		s,
		"girdra_mark_notification_unread",
		"Mark a notification as unread.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in notificationIDIn) (any, error) {
			return nil, s.notificationAction(
				ctx,
				in.ID,
				func(user string) error { return s.notifications.SetRead(ctx, user, in.ID, false) },
			)
		},
	)
	add(
		s,
		"girdra_clear_notification",
		"Clear a notification. The related data is kept.",
		mcpauth.ScopeWrite,
		false,
		true,
		func(ctx context.Context, in notificationIDIn) (any, error) {
			return nil, s.notificationAction(
				ctx,
				in.ID,
				func(user string) error { return s.notifications.Archive(ctx, user, in.ID) },
			)
		},
	)
	add(s, "girdra_restore_notification", "Restore a cleared notification.", mcpauth.ScopeWrite, false, false,
		func(ctx context.Context, in notificationIDIn) (any, error) {
			return nil, s.notificationAction(
				ctx,
				in.ID,
				func(user string) error { return s.notifications.Restore(ctx, user, in.ID) },
			)
		})
	add(
		s,
		"girdra_snooze_notification",
		"Snooze a notification until an RFC 3339 date.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in notificationSnoozeIn) (any, error) {
			until, err := time.Parse(time.RFC3339, in.Until)
			if err != nil {
				return nil, err
			}

			return nil, s.notificationAction(
				ctx,
				in.ID,
				func(user string) error { return s.notifications.Snooze(ctx, user, in.ID, until) },
			)
		},
	)
}

func (s *Services) notificationAction(ctx context.Context, id string, action func(string) error) error {
	if s.notifications == nil {
		return fmt.Errorf("inbox not available")
	}

	token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || token.Subject == "" {
		return fmt.Errorf("MCP user not found")
	}

	if id == "" {
		return fmt.Errorf("ID required")
	}

	return action(token.Subject)
}
