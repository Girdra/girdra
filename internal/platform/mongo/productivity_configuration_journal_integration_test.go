package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivityConfigurationJournalMutations(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	ownerID, workspaceID := "owner-journal-it", "workspace-journal-it"

	taskType := productivity.TaskType{
		ID: "task-type-journal-it", OwnerID: ownerID, WorkspaceID: workspaceID,
		Name: "Action", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskType(ctx, taskType); err != nil {
		t.Fatalf("create task type: %v", err)
	}

	taskType.Name, taskType.Version = "Updated action", 2
	if err := repo.UpdateTaskType(ctx, taskType); err != nil {
		t.Fatalf("update task type: %v", err)
	}

	template := productivity.ItemTemplate{
		ID: "template-journal-it", OwnerID: ownerID, WorkspaceID: workspaceID,
		Name: "Nouvelle action", ItemType: taskType.ID,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateItemTemplate(ctx, template); err != nil {
		t.Fatalf("create item template: %v", err)
	}

	template.Name, template.Version = "Updated action", 2
	if err := repo.UpdateItemTemplate(ctx, template); err != nil {
		t.Fatalf("update item template: %v", err)
	}

	events, head, err := repo.syncJournal.ReadAfter(ctx, ownerID, workspaceID, 0, 10)
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}

	want := []struct {
		entity    string
		entityID  string
		version   uint64
		operation string
	}{
		{"task_type", taskType.ID, 1, "created"},
		{"task_type", taskType.ID, 2, "updated"},
		{"item_template", template.ID, 1, "created"},
		{"item_template", template.ID, 2, "updated"},
	}
	if head != uint64(len(want)) || len(events) != len(want) {
		t.Fatalf("journal events = %d, head = %d; want %d events", len(events), head, len(want))
	}

	for i, expected := range want {
		event := events[i]
		if event.Seq != uint64(i+1) || event.WorkspaceID != workspaceID ||
			event.Entity != expected.entity || event.EntityID != expected.entityID ||
			event.Version != expected.version || event.Operation != expected.operation ||
			event.ClientMutationID != "" {
			t.Errorf("event %d = %#v; want seq=%d workspace=%q entity=%q id=%q version=%d op=%q and no mutation ID",
				i, event, i+1, workspaceID, expected.entity, expected.entityID, expected.version, expected.operation)
		}
	}

	if err := repo.UpdateTaskType(ctx, taskType); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale task type update error = %v, want conflict", err)
	}

	if err := repo.UpdateItemTemplate(ctx, template); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale item template update error = %v, want conflict", err)
	}

	events, head, err = repo.syncJournal.ReadAfter(ctx, ownerID, workspaceID, 0, 10)
	if err != nil || head != uint64(len(want)) || len(events) != len(want) {
		t.Fatalf("stale updates changed journal: events=%d head=%d err=%v", len(events), head, err)
	}
}
