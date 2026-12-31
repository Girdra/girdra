package workflowtools

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"girdra.dev/girdra/internal/notification"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/workflow"
)

type itemServiceFake struct {
	item    productivity.Item
	list    productivity.OrganizationList
	updated productivity.Item
	owner   string
	updates int
	fields  []productivity.FieldDefinition
}

func (s *itemServiceFake) GetItem(_ context.Context, owner, id string) (productivity.Item, error) {
	s.owner = owner
	if id != s.item.ID {
		return productivity.Item{}, errors.New("not found")
	}

	return s.item, nil
}

func (s *itemServiceFake) UpdateItem(_ context.Context, item productivity.Item) (productivity.Item, error) {
	s.updated, s.updates = item, s.updates+1

	return item, nil
}

func (s *itemServiceFake) ArchiveItem(context.Context, string, string, uint64, bool) (productivity.Item, error) {
	return s.item, nil
}

func (s *itemServiceFake) GetList(context.Context, string, string) (productivity.OrganizationList, error) {
	return s.list, nil
}

func (s *itemServiceFake) ListFields(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return s.fields, nil
}

type resultStoreFake struct {
	mu     sync.Mutex
	values map[Key]any
	errors map[Key]error
}

func (s *resultStoreFake) Do(
	_ context.Context,
	key Key,
	_ time.Duration,
	_ time.Time,
	fn func() (any, error),
) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if value, ok := s.values[key]; ok {
		return value, nil
	}

	if err, ok := s.errors[key]; ok {
		return nil, err
	}

	value, err := fn()
	if err != nil {
		if s.errors == nil {
			s.errors = map[Key]error{}
		}

		s.errors[key] = err
	} else {
		if s.values == nil {
			s.values = map[Key]any{}
		}

		s.values[key] = value
	}

	return value, err
}

type inboxFake struct{ value notification.Notification }

func (s *inboxFake) Notify(
	_ context.Context,
	value notification.Notification,
	_ bool,
) (notification.Notification, error) {
	s.value = value

	return value, nil
}

func TestFieldMutationUsesRequestScopeAndReplaysIdempotently(t *testing.T) {
	items := &itemServiceFake{
		item:   productivity.Item{ID: "item", ListID: "list", OwnerID: "owner", Version: 2},
		list:   productivity.OrganizationList{ID: "list", OwnerID: "owner", SpaceID: "workspace"},
		fields: []productivity.FieldDefinition{{ID: "field", Type: productivity.FieldText}},
	}
	store := &resultStoreFake{values: map[Key]any{}}
	registry := New(items, nil, store).Tools()

	tool, ok := registry.Resolve(ItemFieldMutation)
	if !ok {
		t.Fatal("field tool not allow-listed")
	}

	request := workflow.ToolRequest{
		OwnerID: "owner", WorkspaceID: "workspace", IdempotencyKey: "wf:occ:0",
		WorkflowID: "workflow", OccurrenceKey: "occurrence", ActionIndex: 0,
		Parameters: map[string]any{
			"itemId": "item", "field": "field", "value": "updated", "version": 2,
			"ownerId": "attacker", "workspaceId": "other",
		},
	}
	if _, err := tool.Execute(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	request.Parameters["version"] = 3
	if _, err := tool.Execute(context.Background(), request); err == nil {
		t.Fatal("une même clé d’idempotence avec des paramètres différents doit être refusée")
	}

	if items.owner != "owner" || items.updates != 1 || items.updated.Fields["field"].Text != "updated" {
		t.Fatalf(
			"scope or idempotency violated: owner=%q updates=%d item=%#v",
			items.owner,
			items.updates,
			items.updated,
		)
	}
}

func TestConcurrentMutationClaimAppliesItemOnlyOnce(t *testing.T) {
	items := &itemServiceFake{
		item: productivity.Item{ID: "item", ListID: "list", OwnerID: "owner", Version: 1},
		list: productivity.OrganizationList{ID: "list", OwnerID: "owner", SpaceID: "workspace"},
	}
	tool, _ := New(items, nil, &resultStoreFake{}).Tools().Resolve(ItemStatusChange)
	request := workflow.ToolRequest{
		OwnerID: "owner", WorkspaceID: "workspace", WorkflowID: "workflow",
		OccurrenceKey: "occurrence", ActionIndex: 0, IdempotencyKey: "workflow:occurrence:0",
		Parameters: map[string]any{"itemId": "item", "status": "Done", "version": 1},
	}

	var wait sync.WaitGroup

	errs := make(chan error, 2)

	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()

			_, err := tool.Execute(context.Background(), request)
			errs <- err
		}()
	}

	wait.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	if items.updates != 1 {
		t.Fatalf("item updated %d times, want once", items.updates)
	}
}

func TestToolsOnlyExposeConfiguredServicesAndEnforceWorkspace(t *testing.T) {
	if got := New(nil, nil, nil).Tools(); len(got.Catalog()) != 0 {
		t.Fatalf("unconfigured tools exposed: %#v", got)
	}

	items := &itemServiceFake{
		item: productivity.Item{ID: "item", ListID: "list", Version: 1},
		list: productivity.OrganizationList{OwnerID: "owner", SpaceID: "different"},
	}
	registry := New(items, nil, &resultStoreFake{values: map[Key]any{}}).Tools()
	tool, _ := registry.Resolve(ItemStatusChange)

	_, err := tool.Execute(context.Background(), workflow.ToolRequest{
		OwnerID: "owner", WorkspaceID: "workspace", IdempotencyKey: "key",
		WorkflowID: "workflow", OccurrenceKey: "occurrence", ActionIndex: 0,
		Parameters: map[string]any{"itemId": "item", "status": "Done", "version": 1},
	})
	if err == nil || items.updates != 0 {
		t.Fatalf("cross-workspace mutation passed: err=%v updates=%d", err, items.updates)
	}
}

func TestNotificationUsesExecutionScope(t *testing.T) {
	inbox := &inboxFake{}
	tools := New(nil, inbox, &resultStoreFake{values: map[Key]any{}}).Tools()

	tool, ok := tools.Resolve(InboxNotify)
	if !ok {
		t.Fatal("Inbox tool not allow-listed")
	}

	_, err := tool.Execute(context.Background(), workflow.ToolRequest{
		OwnerID: "owner", WorkspaceID: "workspace", IdempotencyKey: "wf:occ:0",
		WorkflowID: "workflow", OccurrenceKey: "occurrence", ActionIndex: 0,
		Parameters: map[string]any{"title": "Title", "body": "Body", "workspaceId": "attacker"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if inbox.value.UserID != "owner" || inbox.value.WorkspaceID != "workspace" ||
		inbox.value.SourceEventID != "wf:occ:0" {
		t.Fatalf("notification scope/idempotence wrong: %#v", inbox.value)
	}
}

func TestAssigneesChangeReplacesTheMembersOfAnItem(t *testing.T) {
	items := &itemServiceFake{
		item: productivity.Item{ID: "item", ListID: "list", OwnerID: "owner", Version: 2, Assignees: []string{"lea"}},
		list: productivity.OrganizationList{ID: "list", OwnerID: "owner", SpaceID: "workspace"},
	}
	tool, _ := New(items, nil, &resultStoreFake{}).Tools().Resolve(ItemAssigneesChange)
	request := workflow.ToolRequest{
		OwnerID: "owner", WorkspaceID: "workspace", WorkflowID: "workflow",
		OccurrenceKey: "occurrence", ActionIndex: 0, IdempotencyKey: "workflow:occurrence:0",
		Parameters: map[string]any{"itemId": "item", "assignees": []any{"camille", "owner"}, "version": 2},
	}

	if _, err := tool.Execute(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	if got := items.updated.Assignees; len(got) != 2 || got[0] != "camille" || got[1] != "owner" {
		t.Fatalf("assignees = %v", got)
	}

	request.IdempotencyKey, request.OccurrenceKey = "workflow:other:0", "other"
	request.Parameters["assignees"] = []any{1}

	if _, err := tool.Execute(context.Background(), request); err == nil {
		t.Fatal("assignees must be member IDs")
	}
}
