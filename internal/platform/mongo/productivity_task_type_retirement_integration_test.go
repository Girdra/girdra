package mongo

import (
	"context"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/workflow"
)

func TestProductivityTaskTypeRetirementReplacesWorkspaceReferencesAtomically(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	owner, workspace, otherWorkspace := "owner-retire", "space-retire", "space-other"
	source := productivity.TaskType{
		ID: "type-bug", OwnerID: owner, WorkspaceID: workspace, Name: "Bug",
		SingularName: "Bug", PluralName: "Bugs", DefaultForLists: true, Active: true,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	target := productivity.TaskType{
		ID: "type-task", OwnerID: owner, WorkspaceID: workspace, Name: "Task",
		SingularName: "Task", PluralName: "Tasks", Active: true,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	for _, taskType := range []productivity.TaskType{source, target} {
		if err := repo.CreateTaskType(ctx, taskType); err != nil {
			t.Fatalf("create task type %q: %v", taskType.Name, err)
		}
	}

	seedTaskTypeRetirementLists(t, ctx, repo, owner, workspace, otherWorkspace, source, now)
	seedTaskTypeRetirementItems(t, ctx, repo, owner, source, now)
	seedTaskTypeRetirementTemplates(t, ctx, repo, owner, workspace, otherWorkspace, source, now)
	seedTaskTypeRetirementViews(t, ctx, repo, owner, source, now)
	seedTaskTypeRetirementWorkflows(t, ctx, repo, owner, workspace, otherWorkspace, source, now)

	retired, err := repo.ReplaceTaskTypeReferences(ctx, source, target, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("replace task type references: %v", err)
	}

	if retired.ArchivedAt == nil || retired.Version != source.Version+1 || retired.DefaultForLists {
		t.Fatalf("source type was not archived: %#v", retired)
	}

	storedTarget, err := repo.GetTaskType(ctx, owner, target.ID)
	if err != nil || !storedTarget.DefaultForLists || storedTarget.Version != target.Version+1 {
		t.Fatalf("target did not inherit default: %#v, %v", storedTarget, err)
	}

	assertTaskTypeRetirementItems(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementLists(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementTemplates(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementViews(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementWorkflows(t, ctx, repo, owner, workspace, source, target)
}

func TestProductivityBaseTaskTypeReplacementReplacesWorkspaceReferencesAtomically(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	owner, workspace, otherWorkspace := "owner-base-task", "space-base-task", "space-other"
	source := productivity.TaskType{Name: productivity.BaseTaskTypeName}

	target := productivity.TaskType{
		ID: "type-bug", OwnerID: owner, WorkspaceID: workspace, Name: "Bug",
		SingularName: "Bug", PluralName: "Bugs", Active: true,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskType(ctx, target); err != nil {
		t.Fatalf("create target task type: %v", err)
	}

	seedTaskTypeRetirementLists(t, ctx, repo, owner, workspace, otherWorkspace, source, now)

	defaultCommandList := productivity.OrganizationList{
		ID: "list-base-default", OwnerID: owner, Name: "legacy-create", Domain: "follow_up_list",
		SpaceID: workspace, Commands: []productivity.ListCommand{{
			ID: "create-default", Label: "Create", Kind: "create-item",
		}},
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := repo.organizationLists.InsertOne(ctx, organizationListToDTO(defaultCommandList)); err != nil {
		t.Fatalf("create legacy default command list: %v", err)
	}

	seedTaskTypeRetirementItems(t, ctx, repo, owner, source, now)
	seedTaskTypeRetirementTemplates(t, ctx, repo, owner, workspace, otherWorkspace, source, now)
	seedTaskTypeRetirementViews(t, ctx, repo, owner, source, now)
	seedTaskTypeRetirementWorkflows(t, ctx, repo, owner, workspace, otherWorkspace, source, now)

	mapped, err := repo.ReplaceBaseTaskTypeReferences(ctx, owner, workspace, target, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("replace base task type references: %v", err)
	}

	if mapped.ID != target.ID || !mapped.DefaultForLists || mapped.Version != target.Version+1 {
		t.Fatalf("target did not inherit the base default: %#v", mapped)
	}

	storedTarget, err := repo.GetTaskType(ctx, owner, target.ID)
	if err != nil || !storedTarget.DefaultForLists || storedTarget.Version != target.Version+1 {
		t.Fatalf("stored target did not inherit the base default: %#v, %v", storedTarget, err)
	}

	assertTaskTypeRetirementItems(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementLists(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementTemplates(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementViews(t, ctx, repo, owner, source, target)
	assertTaskTypeRetirementWorkflows(t, ctx, repo, owner, workspace, source, target)

	storedDefaultList, err := repo.GetOrganizationList(ctx, owner, defaultCommandList.ID)
	if err != nil || len(storedDefaultList.Commands) != 1 ||
		storedDefaultList.Commands[0].ItemType != target.Name {
		t.Fatalf("legacy default command was not transferred: %#v, %v", storedDefaultList, err)
	}
}

func seedTaskTypeRetirementLists(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner, workspace, otherWorkspace string,
	source productivity.TaskType,
	now time.Time,
) {
	t.Helper()

	for _, list := range []productivity.OrganizationList{
		{
			ID: "list-retire", OwnerID: owner, Name: "list-retire", Domain: "follow_up_list",
			SpaceID: workspace, Commands: []productivity.ListCommand{
				{ID: "create-bug", Label: "Nouveau bug", Kind: "create-item", ItemType: source.Name},
			},
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "list-other", OwnerID: owner, Name: "list-other", Domain: "follow_up_list",
			SpaceID: otherWorkspace, Commands: []productivity.ListCommand{
				{ID: "create-other", Label: "Nouveau bug", Kind: "create-item", ItemType: source.Name},
			},
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "list-projected", OwnerID: owner, Name: "list-projected", Domain: "follow_up_list",
			SpaceID: workspace, Capability: productivity.ListCapabilityProjected,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := repo.CreateOrganizationList(ctx, list); err != nil {
			t.Fatalf("create list %q: %v", list.ID, err)
		}
	}
}

func seedTaskTypeRetirementItems(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source productivity.TaskType,
	now time.Time,
) {
	t.Helper()

	for _, item := range []productivity.Item{
		{
			ID: "item-active", OwnerID: owner, ListID: "list-retire", Type: source.Name, Title: "item-active",
			Description: "preserved", Status: "To do", Fields: map[string]productivity.CustomValue{
				"field-note": {Type: productivity.FieldText, Text: "valeur preserved"},
			},
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-archived", OwnerID: owner, ListID: "list-retire", Type: source.Name,
			Title: "item-archived", Description: "preserved", Status: "To do",
			Fields: map[string]productivity.CustomValue{
				"field-note": {Type: productivity.FieldText, Text: "valeur preserved"},
			},
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-other", OwnerID: owner, ListID: "list-other", Type: source.Name,
			Title: "item-other", Description: "", Status: "To do", Version: 1,
			CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-projected", OwnerID: owner, ListID: "list-projected", Type: source.Name,
			Title: "item-projected", Description: "", Status: "To do", Version: 1,
			CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := repo.CreateItem(ctx, item); err != nil {
			t.Fatalf("create item %q: %v", item.ID, err)
		}
	}

	archivedItem, err := repo.GetItem(ctx, owner, "item-archived")
	if err != nil {
		t.Fatalf("get item before archiving: %v", err)
	}

	archivedItem.Version++
	archivedItem.UpdatedAt = now

	archivedItem.Archive = domain.Archive{ArchivedAt: &now}
	if err = repo.UpdateItem(ctx, archivedItem); err != nil {
		t.Fatalf("archive item: %v", err)
	}
}

func seedTaskTypeRetirementTemplates(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner, workspace, otherWorkspace string,
	source productivity.TaskType,
	now time.Time,
) {
	t.Helper()

	for _, template := range []productivity.ItemTemplate{
		{
			ID: "template-active", OwnerID: owner, WorkspaceID: workspace,
			Name: "Active template", ItemType: source.Name, Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "template-archived", OwnerID: owner, WorkspaceID: workspace,
			Name: "Archived template", ItemType: source.Name, Version: 1,
			Archive: domain.Archive{ArchivedAt: &now}, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "template-other", OwnerID: owner, WorkspaceID: otherWorkspace,
			Name: "Template in another space", ItemType: source.Name, Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := repo.CreateItemTemplate(ctx, template); err != nil {
			t.Fatalf("create item template %q: %v", template.ID, err)
		}
	}
}

func seedTaskTypeRetirementViews(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source productivity.TaskType,
	now time.Time,
) {
	t.Helper()

	createView := func(view productivity.SavedView) {
		t.Helper()

		if err := repo.CreateView(ctx, view); err != nil {
			t.Fatalf("create saved view %q: %v", view.ID, err)
		}
	}
	createView(productivity.SavedView{
		ID: "view-flat", OwnerID: owner, Name: "view-flat", Domain: "follow_up_list",
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewTable, ListIDs: []string{"list-retire"},
			Filters: []productivity.ViewFilter{{Field: "type", Operator: "in", Values: []string{source.Name}}},
		},
		Location: &productivity.ViewLocation{Level: "list", ID: "list-retire"},
		Version:  1, CreatedAt: now, UpdatedAt: now,
	})
	createView(productivity.SavedView{
		ID: "view-expression", OwnerID: owner, Name: "view-expression", Domain: "follow_up_list",
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewTable, ListIDs: []string{"list-retire"},
			FilterExpression: &productivity.ViewFilterExpression{
				Logic: "and",
				Filters: []productivity.ViewFilterExpressionFilter{
					{Field: "type", Operator: "in", Values: []string{source.Name}},
				},
			},
		},
		Location: &productivity.ViewLocation{Level: "list", ID: "list-retire"},
		Version:  1, Archive: domain.Archive{ArchivedAt: &now}, CreatedAt: now, UpdatedAt: now,
	})
	createView(productivity.SavedView{
		ID: "view-legacy", OwnerID: owner, Name: "Vue historique", Domain: "follow_up_list",
		Filters:  map[string]string{"type": source.Name},
		Location: &productivity.ViewLocation{Level: "list", ID: "list-retire"},
		Version:  1, CreatedAt: now, UpdatedAt: now,
	})
	createView(productivity.SavedView{
		ID: "view-other", OwnerID: owner, Name: "view-other", Domain: "follow_up_list",
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewTable, ListIDs: []string{"list-other"},
			Filters: []productivity.ViewFilter{{Field: "type", Operator: "in", Values: []string{source.Name}}},
		},
		Location: &productivity.ViewLocation{Level: "list", ID: "list-other"},
		Version:  1, CreatedAt: now, UpdatedAt: now,
	})
}

func seedTaskTypeRetirementWorkflows(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner, workspace, otherWorkspace string,
	source productivity.TaskType,
	now time.Time,
) {
	t.Helper()

	for _, value := range []workflow.Workflow{
		taskTypeRetirementWorkflow("workflow-active", owner, workspace, false, source, now),
		taskTypeRetirementWorkflow("workflow-archived", owner, workspace, true, source, now),
		taskTypeRetirementWorkflow("workflow-other", owner, otherWorkspace, false, source, now),
	} {
		if _, err := repo.workflows.InsertOne(ctx, workflowToDocument(value)); err != nil {
			t.Fatalf("create workflow %q: %v", value.ID, err)
		}
	}
}

func taskTypeRetirementWorkflow(
	id, owner, workspace string,
	archived bool,
	source productivity.TaskType,
	now time.Time,
) workflow.Workflow {
	value := workflow.Workflow{
		ID: id, OwnerID: owner, WorkspaceID: workspace, Name: id, Version: 1, Active: !archived,
		Triggers: []workflow.Trigger{{
			Kind: workflow.StatusAge, Source: "productivity", Event: "status_age",
			Status: "To do", Days: 1, LocationID: "list-retire",
			Conditions: []workflow.Condition{{Field: "type", Equals: source.Name}},
		}},
		Actions: []workflow.Action{{
			Tool: "create-item",
			Parameters: map[string]workflow.Value{
				"type":     {Type: workflow.String, Literal: source.Name},
				"itemType": {Type: workflow.String, Literal: source.Name},
			},
		}},
		Retry: workflow.RetryPolicy{MaxAttempts: 1},
	}
	if archived {
		value.ArchivedAt = &now
	}

	return value
}

func assertTaskTypeRetirementItems(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source, target productivity.TaskType,
) {
	t.Helper()

	for _, id := range []string{"item-active", "item-archived"} {
		item, err := repo.GetItem(ctx, owner, id)
		if err != nil || item.Type != target.Name || item.Status != "To do" ||
			item.Description != "preserved" || item.Fields["field-note"].Text != "valeur preserved" {
			t.Fatalf("item %q was not safely transferred: %#v, %v", id, item, err)
		}

		if (id == "item-archived") != item.IsArchived() {
			t.Fatalf("item %q archive state changed: %#v", id, item)
		}
	}

	for _, id := range []string{"item-other", "item-projected"} {
		item, err := repo.GetItem(ctx, owner, id)
		if err != nil || item.Type != source.Name {
			t.Fatalf("unmanaged item %q changed: %#v, %v", id, item, err)
		}
	}
}

func assertTaskTypeRetirementLists(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source, target productivity.TaskType,
) {
	t.Helper()

	for _, test := range []struct {
		id   string
		want string
	}{
		{id: "list-retire", want: target.Name},
		{id: "list-other", want: source.Name},
		{id: "list-projected", want: ""},
	} {
		list, err := repo.GetOrganizationList(ctx, owner, test.id)
		if err != nil {
			t.Fatalf("get list %q: %v", test.id, err)
		}

		if len(list.Commands) == 0 {
			continue
		}

		if list.Commands[0].ItemType != test.want {
			t.Fatalf("list command on %q became %q, want %q", test.id, list.Commands[0].ItemType, test.want)
		}
	}
}

func assertTaskTypeRetirementTemplates(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source, target productivity.TaskType,
) {
	t.Helper()

	for _, id := range []string{"template-active", "template-archived"} {
		template, err := repo.GetItemTemplate(ctx, owner, id)
		if err != nil || template.ItemType != target.Name {
			t.Fatalf("template %q was not transferred: %#v, %v", id, template, err)
		}
	}

	template, err := repo.GetItemTemplate(ctx, owner, "template-other")
	if err != nil || template.ItemType != source.Name {
		t.Fatalf("other workspace template changed: %#v, %v", template, err)
	}
}

func assertTaskTypeRetirementViews(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner string,
	source, target productivity.TaskType,
) {
	t.Helper()

	views, err := repo.ListViews(ctx, owner, productivity.Filter{})
	if err != nil {
		t.Fatal(err)
	}

	for _, view := range views {
		switch view.ID {
		case "view-flat":
			if view.Configuration.Filters[0].Values[0] != target.Name {
				t.Fatalf("flat type filter was not transferred: %#v", view.Configuration.Filters)
			}
		case "view-expression":
			if view.Configuration.FilterExpression.Filters[0].Values[0] != target.Name || !view.IsArchived() {
				t.Fatalf("expression type filter/archive was not preserved: %#v", view)
			}
		case "view-legacy":
			if view.Filters["type"] != target.Name {
				t.Fatalf("legacy type filter was not transferred: %#v", view.Filters)
			}
		case "view-other":
			if view.Configuration.Filters[0].Values[0] != source.Name {
				t.Fatalf("other workspace view changed: %#v", view.Configuration.Filters)
			}
		}
	}
}

func assertTaskTypeRetirementWorkflows(
	t *testing.T,
	ctx context.Context,
	repo *ProductivityRepository,
	owner, workspace string,
	source, target productivity.TaskType,
) {
	t.Helper()

	workflowRepo := NewWorkflowRepository(repo.db)
	for _, id := range []string{"workflow-active", "workflow-archived"} {
		value, err := workflowRepo.Get(ctx, owner, workspace, id)
		if err != nil || value.Triggers[0].Conditions[0].Equals != target.Name ||
			value.Actions[0].Parameters["type"].Literal != target.Name ||
			value.Actions[0].Parameters["itemType"].Literal != target.Name {
			t.Fatalf("workflow %q was not transferred: %#v, %v", id, value, err)
		}

		if (id == "workflow-archived") != (value.ArchivedAt != nil) {
			t.Fatalf("workflow %q archive state changed: %#v", id, value)
		}
	}

	value, err := workflowRepo.Get(ctx, owner, "space-other", "workflow-other")
	if err != nil || value.Triggers[0].Conditions[0].Equals != source.Name ||
		value.Actions[0].Parameters["type"].Literal != source.Name ||
		value.Actions[0].Parameters["itemType"].Literal != source.Name {
		t.Fatalf("other workspace workflow changed: %#v, %v", value, err)
	}
}
