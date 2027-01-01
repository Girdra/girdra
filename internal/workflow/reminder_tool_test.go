package workflow

import (
	"context"
	"errors"
	"testing"

	"go.girdra.dev/girdra/internal/notification"
)

type reminderInbox struct {
	event notification.InboxEvent
	err   error
}

func (inbox *reminderInbox) NotifyInboxEvent(
	_ context.Context,
	event notification.InboxEvent,
) (notification.Notification, error) {
	inbox.event = event

	return notification.Notification{ID: "notification-1"}, inbox.err
}

func TestReminderToolCreatesScopedIdempotentInboxEvent(t *testing.T) {
	inbox := &reminderInbox{}
	tool := NewReminderTool("owner-1", "workspace-1", inbox)
	request := ToolRequest{
		WorkflowID: "workflow-1", OccurrenceKey: "due/2026-05-01", ActionIndex: 2,
		Parameters: map[string]any{"itemId": "item-1", "title": "Maintenance", "body": "To do", "route": "/lists"},
	}

	output, err := tool.Execute(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if output != "notification-1" || inbox.event.UserID != "owner-1" ||
		inbox.event.WorkspaceID != "workspace-1" || inbox.event.ItemID != "item-1" ||
		inbox.event.Type != "reminder.due" {
		t.Fatalf("unexpected reminder result/event: output=%v event=%+v", output, inbox.event)
	}

	firstIdentity := inbox.event.SourceEventID

	if _, err = tool.Execute(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	if inbox.event.SourceEventID != firstIdentity {
		t.Fatalf("replay changed source event identity: %q != %q", inbox.event.SourceEventID, firstIdentity)
	}
}

func TestReminderToolRequiresScopedIdentityAndPropagatesRetryableErrors(t *testing.T) {
	request := ToolRequest{
		WorkflowID: "workflow-1", OccurrenceKey: "occurrence-1",
		Parameters: map[string]any{"itemId": "item-1", "title": "Maintenance"},
	}
	if _, err := NewReminderTool(
		"",
		"workspace-1",
		&reminderInbox{},
	).Execute(context.Background(), request); err == nil {
		t.Fatal("expected missing owner to be rejected")
	}

	wantErr := errors.New("temporary Inbox failure")
	inbox := &reminderInbox{err: wantErr}

	_, err := NewReminderTool("owner-1", "workspace-1", inbox).Execute(context.Background(), request)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected retryable Inbox error, got %v", err)
	}
}
