package workflow

import (
	"context"
	"fmt"
	"strings"

	"go.girdra.dev/girdra/internal/notification"
)

// InboxEventNotifier is the narrow Inbox capability used by the reminder tool.
type InboxEventNotifier interface {
	NotifyInboxEvent(context.Context, notification.InboxEvent) (notification.Notification, error)
}

// ReminderTool creates an idempotent, workspace-scoped Inbox reminder.
// Construct one per owner/workspace; do not share it across principals.
type ReminderTool struct {
	ownerID     string
	workspaceID string
	inbox       InboxEventNotifier
}

func NewReminderTool(ownerID, workspaceID string, inbox InboxEventNotifier) *ReminderTool {
	return &ReminderTool{
		ownerID: strings.TrimSpace(ownerID), workspaceID: strings.TrimSpace(workspaceID), inbox: inbox,
	}
}

func (t *ReminderTool) Execute(ctx context.Context, request ToolRequest) (any, error) {
	if t == nil || t.inbox == nil || !validKey(t.ownerID) || !validKey(t.workspaceID) ||
		!validKey(request.WorkflowID) || !validKey(request.OccurrenceKey) {
		return nil, fmt.Errorf("reminder tool requires owner, workspace and stable workflow occurrence identity")
	}

	itemID, _ := request.Parameters["itemId"].(string)
	title, _ := request.Parameters["title"].(string)
	body, _ := request.Parameters["body"].(string)
	route, _ := request.Parameters["route"].(string)

	if strings.TrimSpace(itemID) == "" || strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("reminder itemId and title are required")
	}

	result, err := t.inbox.NotifyInboxEvent(ctx, notification.InboxEvent{
		SourceEventID: fmt.Sprintf("workflow/%s/%s/%d", request.WorkflowID, request.OccurrenceKey, request.ActionIndex),
		UserID:        t.ownerID,
		WorkspaceID:   t.workspaceID,
		ItemID:        strings.TrimSpace(itemID),
		Type:          "reminder.due",
		Title:         strings.TrimSpace(title),
		Body:          strings.TrimSpace(body),
		Route:         route,
		Context:       map[string]string{"workflowId": request.WorkflowID, "occurrenceKey": request.OccurrenceKey},
	})
	if err != nil {
		return nil, err
	}

	return result.ID, nil
}

// ReminderTools returns the reminder capability under its sole allow-listed name.
func ReminderTools(ownerID, workspaceID string, inbox InboxEventNotifier) ToolRegistryMap {
	return ToolRegistryMap{"girdra_create_inbox_reminder": NewReminderTool(ownerID, workspaceID, inbox)}
}
