package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/productivity"
)

const dependencyResolvedJobKind = "notification.dependency.resolved"

// dependencyInboxNotifier persists a retryable delivery job. Inbox writes stay
// outside item completion and are deduplicated by link plus blocker version.
type dependencyInboxNotifier struct {
	jobs   job.Repository
	runner *job.Runner
}

func (n dependencyInboxNotifier) NotifyItemDependencyResolved(
	ctx context.Context, event productivity.ItemDependencyEvent,
) error {
	if strings.TrimSpace(event.WorkspaceID) == "" {
		return nil
	}

	code := "unblocked"
	if event.Remaining > 0 {
		code = "still_blocked"
	}

	route := ""
	if event.Dependent.PublicID != "" {
		route = productivity.ItemPath(event.Dependent.PublicID)
	}

	now := time.Now().UTC()
	sourceID := fmt.Sprintf("item-link/%s/resolved/%d", event.LinkID, event.Blocker.Version)
	payload := map[string]string{
		"sourceEventId":    sourceID,
		"userId":           event.OwnerID,
		"workspaceId":      event.WorkspaceID,
		"itemId":           event.Dependent.ID,
		"notificationType": "dependency.resolved",
		"code":             code,
		"item":             itemLabel(event.Dependent),
		"blocker":          itemLabel(event.Blocker),
		"count":            strconv.Itoa(event.Remaining),
		"route":            route,
		"blockerId":        event.Blocker.ID,
		"linkId":           event.LinkID,
	}
	queued := job.Job{
		ID: uuid.NewV7().String(), Kind: dependencyResolvedJobKind,
		Status: job.StatusQueued, Payload: payload,
		ScheduledAt: now, DeduplicationKey: sourceID, CreatedAt: now, UpdatedAt: now,
	}

	if unique, ok := n.jobs.(job.UniqueRepository); ok {
		_, err := unique.EnqueueUnique(ctx, queued)
		if err == nil && n.runner != nil {
			n.runner.Trigger()
		}

		return err
	}

	err := n.jobs.Enqueue(ctx, queued)
	if err == nil && n.runner != nil {
		n.runner.Trigger()
	}

	return err
}

// RegisterDependencyJobs retries Inbox delivery from the durable job queue.
func RegisterDependencyJobs(runner *job.Runner, inbox *notification.Service) {
	runner.Register(dependencyResolvedJobKind, func(
		ctx context.Context,
		queued job.Job,
	) error {
		event, err := dependencyInboxEventFromJob(queued)
		if err != nil {
			return err
		}

		_, err = inbox.NotifyInboxEvent(ctx, event)

		return err
	})
}

func dependencyInboxEventFromJob(queued job.Job) (notification.InboxEvent, error) {
	value := func(key string) (string, error) {
		result := strings.TrimSpace(queued.Payload[key])
		if result == "" {
			return "", fmt.Errorf("dependency notification job is missing %q", key)
		}

		return result, nil
	}

	sourceEventID, err := value("sourceEventId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	userID, err := value("userId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	workspaceID, err := value("workspaceId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	itemID, err := value("itemId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	blockerID, err := value("blockerId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	linkID, err := value("linkId")
	if err != nil {
		return notification.InboxEvent{}, err
	}

	event := notification.InboxEvent{
		SourceEventID: sourceEventID,
		UserID:        userID,
		WorkspaceID:   workspaceID,
		ItemID:        itemID,
		Type:          queued.Payload["notificationType"],
		Route:         queued.Payload["route"],
		Context:       map[string]string{"blockerId": blockerID, "linkId": linkID},
	}

	// Jobs queued by an older version hold the texts themselves.
	if queued.Payload["code"] == "" {
		if event.Title, err = value("notificationTitle"); err != nil {
			return notification.InboxEvent{}, err
		}

		event.Body, err = value("body")

		return event, err
	}

	event.Code = queued.Payload["code"]
	event.Params = map[string]string{
		"item": queued.Payload["item"], "blocker": queued.Payload["blocker"], "count": queued.Payload["count"],
	}

	return event, nil
}

func itemLabel(item productivity.Item) string {
	if item.PublicID == "" {
		return item.Title
	}

	return item.PublicID + " · " + item.Title
}
