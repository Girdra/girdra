package app

// The old queued payload is retained as a persisted-job compatibility fixture.

import (
	"context"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/productivity"
)

type dependencyJobRepository struct{ queued job.Job }

func (r *dependencyJobRepository) Enqueue(_ context.Context, queued job.Job) error {
	r.queued = queued

	return nil
}

func (r *dependencyJobRepository) EnqueueUnique(_ context.Context, queued job.Job) (bool, error) {
	r.queued = queued

	return true, nil
}

func (*dependencyJobRepository) ClaimDue(context.Context, time.Time, time.Duration) (job.Job, error) {
	return job.Job{}, nil
}

func (*dependencyJobRepository) Complete(context.Context, string, time.Time) error { return nil }
func (*dependencyJobRepository) Fail(context.Context, string, string, time.Time, time.Time) error {
	return nil
}
func (*dependencyJobRepository) Replay(context.Context, string, time.Time) error { return nil }

func TestDependencyInboxEventCanBeRebuiltFromLegacyQueuedJobPayload(t *testing.T) {
	event, err := dependencyInboxEventFromJob(job.Job{Payload: map[string]string{
		"sourceEventId":     "item-link/link-1/resolved/3",
		"userId":            "owner",
		"workspaceId":       "workspace",
		"itemId":            "dependent",
		"notificationTitle": "Bloquant terminé : HS-1 · Bloquant",
		"notificationType":  "dependency.resolved",
		"body":              "HS-2 · Dependent n’est plus bloqué et peut avancer.",
		"route":             "/items/HS-2",
		"blockerId":         "blocker",
		"linkId":            "link-1",
	}})
	if err != nil {
		t.Fatal(err)
	}

	if event.SourceEventID != "item-link/link-1/resolved/3" ||
		event.UserID != "owner" || event.WorkspaceID != "workspace" ||
		event.ItemID != "dependent" || event.Type != "dependency.resolved" ||
		event.Route != "/items/HS-2" || event.Context["blockerId"] != "blocker" ||
		event.Context["linkId"] != "link-1" {
		t.Fatalf("rebuilt notification = %#v", event)
	}
}

func TestDependencyNotifierPersistsIdempotentJob(t *testing.T) {
	repository := &dependencyJobRepository{}
	event := productivity.ItemDependencyEvent{
		OwnerID: "owner", WorkspaceID: "workspace", LinkID: "link",
		Blocker: productivity.Item{ID: "blocker", PublicID: "HS-1", Title: "Bloquant", Version: 4},
		Dependent: productivity.Item{
			ID: "dependent", PublicID: "HS-2", Title: "Dependent",
		},
	}

	if err := (dependencyInboxNotifier{jobs: repository}).NotifyItemDependencyResolved(
		context.Background(), event,
	); err != nil {
		t.Fatal(err)
	}

	queued := repository.queued
	if queued.Kind != dependencyResolvedJobKind || queued.Status != job.StatusQueued ||
		queued.DeduplicationKey != "item-link/link/resolved/4" ||
		queued.Payload["userId"] != "owner" || queued.Payload["workspaceId"] != "workspace" ||
		queued.Payload["itemId"] != "dependent" || queued.Payload["blockerId"] != "blocker" {
		t.Fatalf("queued dependency notification = %#v", queued)
	}
}

func TestDependencyInboxEventRejectsIncompleteJob(t *testing.T) {
	if _, err := dependencyInboxEventFromJob(job.Job{Payload: map[string]string{}}); err == nil {
		t.Fatal("incomplete dependency job unexpectedly produced a notification")
	}
}
