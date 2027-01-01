package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivityConfigurationMongoVersionedCRUD(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	task := productivity.TaskType{
		ID: "task-type-it", OwnerID: "owner-it", WorkspaceID: "workspace-it",
		Name: "Action", SingularName: "Action", PluralName: "Actions",
		Statuses: []string{"To do", "Done"}, Fields: []string{"priority"},
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskType(ctx, task); err != nil {
		t.Fatalf("create task type: %v", err)
	}

	got, err := repo.GetTaskType(ctx, task.OwnerID, task.ID)
	if err != nil || got.Name != task.Name || got.Version != 1 {
		t.Fatalf("read task type = %#v, %v", got, err)
	}

	got.Name, got.Version = "Updated action", 2
	if err := repo.UpdateTaskType(ctx, got); err != nil {
		t.Fatalf("versioned task type update: %v", err)
	}

	if err := repo.UpdateTaskType(ctx, got); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale update error = %v, want conflict", err)
	}

	listed, err := repo.ListTaskTypes(ctx, task.OwnerID, task.WorkspaceID, nil)
	if err != nil || len(listed) != 1 || listed[0].Name != got.Name {
		t.Fatalf("list task types = %#v, %v", listed, err)
	}

	template := productivity.ItemTemplate{
		ID: "template-it", OwnerID: task.OwnerID, WorkspaceID: task.WorkspaceID,
		Name: "Nouvelle action", ItemType: task.ID, Body: "Description",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err = repo.CreateItemTemplate(ctx, template); err != nil {
		t.Fatalf("create template: %v", err)
	}

	read, err := repo.GetItemTemplate(ctx, template.OwnerID, template.ID)
	if err != nil || read.ItemType != task.ID {
		t.Fatalf("read template = %#v, %v", read, err)
	}

	read.Version++

	read.Archive = domain.Archive{ArchivedAt: &now}
	if err = repo.UpdateItemTemplate(ctx, read); err != nil {
		t.Fatalf("archive template: %v", err)
	}

	archived := true

	listedTemplates, err := repo.ListItemTemplates(ctx, task.OwnerID, task.WorkspaceID, &archived)
	if err != nil || len(listedTemplates) != 1 || !listedTemplates[0].IsArchived() {
		t.Fatalf("list archived templates = %#v, %v", listedTemplates, err)
	}
}
