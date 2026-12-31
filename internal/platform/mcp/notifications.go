package mcp

import (
	"context"
	"fmt"
	"time"

	"girdra.dev/girdra/internal/mcpauth"
	"girdra.dev/girdra/internal/notification"
)

type notificationIDIn struct {
	ID string `json:"id" jsonschema:"identifiant de la notification"`
}

type notificationSnoozeIn struct {
	ID    string `json:"id"    jsonschema:"identifiant de la notification"`
	Until string `json:"until" jsonschema:"date RFC3339 de reprise"`
}

type notificationListIn struct {
	WorkspaceID string `json:"workspaceId,omitempty"`
	Tab         string `json:"tab,omitempty"         jsonschema:"primary,other,later,cleared,all"`
}

type inboxPreferencesIn struct {
	WorkspaceID   string   `json:"workspaceId"             jsonschema:"identifiant de l’espace de travail"`
	Version       int64    `json:"version,omitempty"       jsonschema:"version attendue pour mise à jour"`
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
		"Lit les préférences Inbox du propriétaire et de l’espace.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in inboxPreferencesIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox indisponible")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("utilisateur MCP introuvable")
			}

			return s.notifications.GetPreferences(ctx, token.Subject, in.WorkspaceID)
		},
	)
	add(
		s,
		"girdra_update_inbox_preferences",
		"Met à jour les préférences Inbox avec contrôle de version.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in inboxPreferencesIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox indisponible")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("utilisateur MCP introuvable")
			}

			if in.ShowAll == nil {
				return nil, fmt.Errorf("showAll requis")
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
		"Liste les notifications de l’utilisateur MCP courant.",
		mcpauth.ScopeRead,
		true,
		false,
		func(ctx context.Context, in notificationListIn) (any, error) {
			if s.notifications == nil {
				return nil, fmt.Errorf("inbox indisponible")
			}

			token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
			if !ok || token.Subject == "" {
				return nil, fmt.Errorf("utilisateur MCP introuvable")
			}

			return s.notifications.List(ctx, token.Subject, notification.Filter{
				IncludeArchived: in.Tab == "cleared" || in.Tab == "all",
				ArchivedOnly:    in.Tab == "cleared", Category: in.Tab, WorkspaceID: in.WorkspaceID,
			})
		},
	)
	add(s, "girdra_mark_notification_read", "Marque une notification comme lue.", mcpauth.ScopeWrite, false, false,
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
		"Marque une notification comme non lue.",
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
		"Efface une notification sans supprimer les données métier.",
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
	add(s, "girdra_restore_notification", "Restaure une notification effacée.", mcpauth.ScopeWrite, false, false,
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
		"Snooze une notification jusqu’à une date RFC3339.",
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
		return fmt.Errorf("inbox indisponible")
	}

	token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || token.Subject == "" {
		return fmt.Errorf("utilisateur MCP introuvable")
	}

	if id == "" {
		return fmt.Errorf("identifiant requis")
	}

	return action(token.Subject)
}
