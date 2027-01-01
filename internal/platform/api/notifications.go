package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/notification"
)

type notificationListInput struct {
	Archived    string `query:"archived"    enum:"true,false"`
	Unread      string `query:"unread"      enum:"true,false"`
	Tab         string `query:"tab"         enum:"primary,other,later,cleared,all"`
	WorkspaceID string `query:"workspaceId"`
}

type inboxPreferencesInput struct {
	WorkspaceID string `query:"workspaceId"`
	Body        struct {
		Version       int64    `json:"version"`
		PrimaryEvents []string `json:"primaryEvents"`
		Sort          string   `json:"sort"`
		GroupBy       string   `json:"groupBy"`
		ShowAll       *bool    `json:"showAll"`
		OpenMode      string   `json:"openMode"`
	}
}
type (
	inboxPreferencesOutput struct{ Body inboxPreferencesBody }
	inboxPreferencesBody   struct {
		WorkspaceID   string   `json:"workspaceId"`
		Version       int64    `json:"version"`
		PrimaryEvents []string `json:"primaryEvents"`
		Sort          string   `json:"sort"`
		GroupBy       string   `json:"groupBy"`
		ShowAll       bool     `json:"showAll"`
		OpenMode      string   `json:"openMode"`
	}
)

type notificationReadInput struct {
	ID string `path:"id"`
}

type notificationSnoozeInput struct {
	ID   string `path:"id"`
	Body struct {
		Until string `json:"until" format:"date-time"`
	}
}
type (
	notificationListOutput struct{ Body []notificationBody }
	notificationBody       struct {
		ID           string            `json:"id"`
		Type         string            `json:"type"`
		Severity     string            `json:"severity"`
		Title        string            `json:"title"                  doc:"English title, or the title written by a person."`
		Body         string            `json:"body"                   doc:"English text, or the text written by a person."`
		Code         string            `json:"code,omitempty"         doc:"Stable identifier of the text. Absent when a person wrote it."`
		Params       map[string]string `json:"params,omitempty"       doc:"Variables of the text."`
		Route        string            `json:"route,omitempty"`
		Payload      map[string]string `json:"payload,omitempty"`
		CreatedAt    string            `json:"createdAt"`
		ReadAt       *string           `json:"readAt,omitempty"`
		ArchivedAt   *string           `json:"archivedAt,omitempty"`
		SnoozedUntil *string           `json:"snoozedUntil,omitempty"`
		ItemID       string            `json:"itemId,omitempty"`
		WorkspaceID  string            `json:"workspaceId,omitempty"`
		Context      map[string]string `json:"context,omitempty"`
		Category     string            `json:"category,omitempty"`
	}
)

func notificationBodyOf(value notification.Notification) notificationBody {
	result := notificationBody{
		ID:          value.ID,
		Type:        value.Type,
		Severity:    string(value.Severity),
		Title:       value.Title,
		Body:        value.Body,
		Code:        value.Code,
		Params:      value.Params,
		Route:       value.Route,
		Payload:     value.Payload,
		ItemID:      value.ItemID,
		WorkspaceID: value.WorkspaceID,
		Context:     value.Context,
		Category:    value.Category,
		CreatedAt:   value.CreatedAt.UTC().Format(time.RFC3339),
	}
	if value.ReadAt != nil {
		formatted := value.ReadAt.UTC().Format(time.RFC3339)
		result.ReadAt = &formatted
	}

	if value.ArchivedAt != nil {
		formatted := value.ArchivedAt.UTC().Format(time.RFC3339)
		result.ArchivedAt = &formatted
	}

	if value.SnoozedUntil != nil {
		formatted := value.SnoozedUntil.UTC().Format(time.RFC3339)
		result.SnoozedUntil = &formatted
	}

	return result
}

func (h *Handler) getInboxPreferences(
	ctx context.Context,
	input *inboxPreferencesInput,
) (*inboxPreferencesOutput, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	value, err := h.notifications.GetPreferences(ctx, userID, input.WorkspaceID)
	if err != nil {
		return nil, problem(err)
	}

	return &inboxPreferencesOutput{Body: inboxPreferencesBody{
		WorkspaceID: value.WorkspaceID, Version: value.Version, PrimaryEvents: value.PrimaryEvents,
		Sort: value.Sort, GroupBy: value.GroupBy, ShowAll: value.ShowAll, OpenMode: value.OpenMode,
	}}, nil
}

func (h *Handler) updateInboxPreferences(
	ctx context.Context,
	input *inboxPreferencesInput,
) (*inboxPreferencesOutput, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	body := input.Body
	if body.ShowAll == nil {
		return nil, problem(domain.ErrInvalid)
	}

	value, err := h.notifications.UpdatePreferences(ctx, notification.UserPreferences{
		UserID: userID, WorkspaceID: input.WorkspaceID, PrimaryEvents: body.PrimaryEvents,
		Sort: body.Sort, GroupBy: body.GroupBy, ShowAll: *body.ShowAll, OpenMode: body.OpenMode,
	}, body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &inboxPreferencesOutput{Body: inboxPreferencesBody{
		WorkspaceID: value.WorkspaceID, Version: value.Version, PrimaryEvents: value.PrimaryEvents,
		Sort: value.Sort, GroupBy: value.GroupBy, ShowAll: value.ShowAll, OpenMode: value.OpenMode,
	}}, nil
}

func (h *Handler) currentUserID() (string, error) {
	snapshot := h.settings.Current()
	if snapshot == nil {
		return "", errors.New("runtime configuration not found")
	}

	if snapshot.State.Settings.AuthDisabled {
		return "development@local", nil
	}

	if value := strings.TrimSpace(snapshot.State.Settings.AllowedGoogleEmail); value != "" {
		return strings.ToLower(value), nil
	}

	return "", errors.New("signed-in user not found")
}

func (h *Handler) listNotifications(
	ctx context.Context,
	input *notificationListInput,
) (*notificationListOutput, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	tab := input.Tab
	archivedOnly := tab == "cleared"
	includeArchived := input.Archived == booleanTrue || archivedOnly

	values, err := h.notifications.List(
		ctx,
		userID,
		notification.Filter{
			IncludeArchived: includeArchived,
			ArchivedOnly:    archivedOnly,
			UnreadOnly:      input.Unread == booleanTrue,
			Category:        tab,
			WorkspaceID:     input.WorkspaceID,
		},
	)
	if err != nil {
		return nil, err
	}

	body := make([]notificationBody, 0, len(values))
	for _, value := range values {
		body = append(body, notificationBodyOf(value))
	}

	return &notificationListOutput{Body: body}, nil
}

func (h *Handler) testNotification(
	ctx context.Context,
	_ *struct{},
) (*notificationBody, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	value, err := h.notifications.NotifyWithPushResult(
		ctx,
		notification.Notification{
			UserID:   userID,
			Type:     "test",
			Severity: notification.SeverityInfo,
			Code:     "test",
			Route:    "/notifications",
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	body := notificationBodyOf(value)

	return &body, nil
}

func (h *Handler) markNotificationRead(
	ctx context.Context,
	input *notificationReadInput,
) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.MarkRead(ctx, userID, input.ID); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}

func (h *Handler) markAllNotificationsRead(
	ctx context.Context,
	_ *struct{},
) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.MarkAllRead(ctx, userID); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}

func (h *Handler) archiveNotification(
	ctx context.Context,
	input *notificationReadInput,
) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.Archive(ctx, userID, input.ID); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}

func (h *Handler) markNotificationUnread(ctx context.Context, input *notificationReadInput) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.SetRead(ctx, userID, input.ID, false); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}

func (h *Handler) snoozeNotification(ctx context.Context, input *notificationSnoozeInput) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	until, err := time.Parse(time.RFC3339, input.Body.Until)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.Snooze(ctx, userID, input.ID, until); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}

func (h *Handler) restoreNotification(ctx context.Context, input *notificationReadInput) (*struct{}, error) {
	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.notifications.Restore(ctx, userID, input.ID); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}
