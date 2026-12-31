package productivity

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

type organizationMemory struct {
	lists  map[string]OrganizationList
	items  map[string]Item
	fields map[string]FieldDefinition
}

func (m *organizationMemory) CreateOrganizationList(_ context.Context, v OrganizationList) error {
	m.lists[v.ID] = v

	return nil
}

func (m *organizationMemory) GetOrganizationList(_ context.Context, owner, id string) (OrganizationList, error) {
	v, ok := m.lists[id]
	if !ok || v.OwnerID != owner {
		return OrganizationList{}, domain.ErrNotFound
	}

	return v, nil
}

func (m *organizationMemory) ListOrganizationLists(
	_ context.Context,
	owner string,
	f OrganizationFilter,
) ([]OrganizationList, error) {
	out := []OrganizationList{}

	for _, v := range m.lists {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (m *organizationMemory) UpdateOrganizationList(_ context.Context, v OrganizationList) error {
	current, ok := m.lists[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	m.lists[v.ID] = v

	return nil
}

func TestOrganizationListBatchesResourceAndRelationResolution(t *testing.T) {
	resource := &ResourceRef{Domain: "item", ID: "source-title"}
	relation := &RelationValue{Domain: "item", ID: "related-title"}
	repo := &organizationMemory{
		lists: map[string]OrganizationList{},
		items: map[string]Item{
			"one": {
				ID: "one", OwnerID: "owner", ListID: "list", Resource: resource,
				Fields: map[string]CustomValue{"related": {Relation: relation}},
			},
		},
		fields: map[string]FieldDefinition{},
	}
	resolver := &dashboardBatchResolver{}
	service := NewOrganizationService(repo, organizationTestClock{}, resolver)

	items, err := service.ListItems(context.Background(), "owner", "list", OrganizationFilter{})
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 || items[0].Title != "source-title" ||
		items[0].Fields["related"].Relation.Label != "related-title" {
		t.Fatalf("resolved list item = %+v", items)
	}

	if len(resolver.batches) != 1 || len(resolver.batches[0]) != 2 {
		t.Fatalf("batch calls = %+v, want one batch of resource plus relation", resolver.batches)
	}
}

func TestOrganizationServiceRejectsShortcutCollisionAcrossLists(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"one": {
				ID: "one", OwnerID: "owner", Name: "Un", Domain: "tasks", Version: 1, Visibility: VisibilityPrivate,
				Commands: []ListCommand{{ID: "first", Label: "Ouvrir", Kind: "open-list", Shortcut: "alt+n"}},
			},
			"two": {
				ID: "two", OwnerID: "owner", Name: "Deux", Domain: "tasks", Version: 1, Visibility: VisibilityPrivate,
			},
		},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	_, err := service.UpdateList(context.Background(), OrganizationList{
		ID: "two", OwnerID: "owner", Name: "Deux", Domain: "tasks", Version: 1, Visibility: VisibilityPrivate,
		Commands: []ListCommand{{ID: "second", Label: "Créer", Kind: "open-list", Shortcut: "Alt+N"}},
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("collision inter-liste acceptée: %v", err)
	}
}

func TestOrganizationServiceStatusUpdateIgnoresPreexistingShortcutCollision(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"one": {
				ID:         "one",
				OwnerID:    "owner",
				Name:       "Un",
				Domain:     "follow_up_list",
				Version:    1,
				Visibility: VisibilityPrivate,
				Commands:   []ListCommand{{ID: "first", Label: "Ouvrir", Kind: "open-list", Shortcut: "alt+n"}},
			},
			"two": {
				ID:         "two",
				OwnerID:    "owner",
				Name:       "Deux",
				Domain:     "follow_up_list",
				Version:    1,
				Visibility: VisibilityPrivate,
				Commands:   []ListCommand{{ID: "second", Label: "Créer", Kind: "open-list", Shortcut: "alt+n"}},
			},
		},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	_, err := service.UpdateList(context.Background(), OrganizationList{
		ID: "two", OwnerID: "owner", Name: "Deux", Domain: "follow_up_list", Version: 1, Visibility: VisibilityPrivate,
		Statuses: []ListStatus{{ID: "status-1", Name: "En cours", Group: StatusActive}},
	})
	if err != nil {
		t.Fatalf("la sauvegarde des statuts est bloquée par une collision existante: %v", err)
	}
}

func TestOrganizationServicePreservesAndClearsPullRequestClosingStatus(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"dev": {
				ID: "dev", OwnerID: "owner", Name: "Développement", Domain: "follow_up_list", Version: 1,
				Visibility: VisibilityPrivate, MaxItemDepth: 3, PullRequestClosingStatusID: "testing",
				Statuses: []ListStatus{
					{ID: "doing", Name: "En cours", Group: StatusActive},
					{ID: "testing", Name: "À tester", Group: StatusActive},
				},
			},
		},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	updated, err := service.UpdateList(context.Background(), OrganizationList{
		ID: "dev", OwnerID: "owner", Name: "Développement", Domain: "follow_up_list",
		Version: 1, Visibility: VisibilityPrivate,
	})
	if err != nil {
		t.Fatalf("édition sans champ de clôture PR: %v", err)
	}

	if updated.PullRequestClosingStatusID != "testing" || updated.MaxItemDepth != 3 {
		t.Fatalf("le statut de clôture PR a été perdu: %+v", updated)
	}

	updated, err = service.UpdateList(context.Background(), OrganizationList{
		ID: "dev", OwnerID: "owner", Name: "Développement", Domain: "follow_up_list",
		Version: 2, Visibility: VisibilityPrivate,
		PullRequestClosingStatusSet: true,
	})
	if err != nil {
		t.Fatalf("réinitialisation du statut de clôture PR: %v", err)
	}

	if updated.PullRequestClosingStatusID != "" {
		t.Fatalf("le statut de clôture PR n’a pas été réinitialisé: %+v", updated)
	}
}

func (m *organizationMemory) CreateItem(_ context.Context, v Item) error {
	m.items[v.ID] = v

	return nil
}

func (m *organizationMemory) NextItemPublicID(_ context.Context, owner string) (string, error) {
	return "HS-1", nil
}

func (m *organizationMemory) GetItem(_ context.Context, owner, id string) (Item, error) {
	v, ok := m.items[id]
	if !ok || v.OwnerID != owner {
		return Item{}, domain.ErrNotFound
	}

	return v, nil
}

func (m *organizationMemory) GetItemsByIDs(_ context.Context, owner string, ids []string) ([]Item, error) {
	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		item, ok := m.items[id]
		if !ok || item.OwnerID != owner {
			continue
		}

		items = append(items, item)
	}

	return items, nil
}

func (m *organizationMemory) ListItems(_ context.Context, owner, listID string, f OrganizationFilter) ([]Item, error) {
	out := []Item{}

	for _, v := range m.items {
		if v.OwnerID == owner && v.ListID == listID && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (m *organizationMemory) ListStatusAgeItems(
	_ context.Context,
	owner, listID, status string,
	cutoff time.Time,
	cursor string,
	limit int,
) (StatusAgeItemPage, error) {
	items := make([]Item, 0)
	for _, item := range m.items {
		if item.OwnerID == owner && item.ListID == listID && item.Status == status &&
			!item.IsArchived() && !item.StatusChangedAt.IsZero() &&
			!item.StatusChangedAt.After(cutoff) && item.ID > cursor {
			items = append(items, item)
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	next := ""
	if len(items) > 0 {
		next = items[len(items)-1].ID
	}

	return StatusAgeItemPage{Items: items, NextCursor: next, HasMore: hasMore}, nil
}

func TestStatusAgeItemsArePagedByStableCursorAndBoundedToStatusAndList(t *testing.T) {
	cutoff := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list-1": {ID: "list-1", OwnerID: "owner", SpaceID: "space-1", Name: "Travaux"},
		},
		items: map[string]Item{
			"item-a": {
				ID:              "item-a",
				OwnerID:         "owner",
				ListID:          "list-1",
				Status:          "En cours",
				StatusChangedAt: cutoff.Add(-time.Hour),
			},
			"item-b": {ID: "item-b", OwnerID: "owner", ListID: "list-1", Status: "En cours", StatusChangedAt: cutoff},
			"item-c": {
				ID:              "item-c",
				OwnerID:         "owner",
				ListID:          "list-1",
				Status:          "À faire",
				StatusChangedAt: cutoff.Add(-time.Hour),
			},
			"item-d": {
				ID:              "item-d",
				OwnerID:         "owner",
				ListID:          "list-2",
				Status:          "En cours",
				StatusChangedAt: cutoff.Add(-time.Hour),
			},
			"item-e": {
				ID:              "item-e",
				OwnerID:         "owner",
				ListID:          "list-1",
				Status:          "En cours",
				StatusChangedAt: cutoff.Add(time.Hour),
			},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	first, err := service.ListStatusAgeItems(context.Background(), "owner", "list-1", "En cours", cutoff, "", 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(first.Items) != 1 || first.Items[0].ID != "item-a" || first.NextCursor != "item-a" || !first.HasMore {
		t.Fatalf("first page = %+v", first)
	}

	second, err := service.ListStatusAgeItems(
		context.Background(),
		"owner",
		"list-1",
		"En cours",
		cutoff,
		first.NextCursor,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(second.Items) != 1 || second.Items[0].ID != "item-b" || second.HasMore {
		t.Fatalf("second page = %+v", second)
	}

	if _, err := service.ListStatusAgeItems(
		context.Background(),
		"owner",
		"list-1",
		"En cours",
		cutoff,
		"",
		201,
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("unbounded page limit accepted: %v", err)
	}
}

func TestItemHierarchySupportsDescendantAndParentTypeFilters(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste", Version: 1},
		},
		items: map[string]Item{
			"root":  {ID: "root", OwnerID: "owner", ListID: "list", Type: "project", Version: 1},
			"child": {ID: "child", OwnerID: "owner", ListID: "list", Type: "task", ParentID: "root", Version: 1},
			"leaf":  {ID: "leaf", OwnerID: "owner", ListID: "list", Type: "task", ParentID: "child", Version: 1},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	items, err := service.ListItems(context.Background(), "owner", "list", OrganizationFilter{
		DescendantsOf: "root", ParentType: "task",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 || items[0].ID != "leaf" || items[0].Depth != 2 || items[0].ParentType != "task" {
		t.Fatalf("unexpected filtered descendants: %+v", items)
	}
}

func TestSetItemParentValidatesCyclesAndReturnsDerivedHierarchy(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste", Version: 1},
		},
		items: map[string]Item{
			"parent": {ID: "parent", OwnerID: "owner", ListID: "list", Type: "project", Title: "Projet", Version: 1},
			"child":  {ID: "child", OwnerID: "owner", ListID: "list", Type: "task", Title: "Tâche", Version: 1},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	child, err := service.SetItemParent(context.Background(), "owner", "child", "parent", 1)
	if err != nil {
		t.Fatal(err)
	}

	if child.ParentID != "parent" || child.ParentType != "project" || child.Depth != 1 {
		t.Fatalf("hiérarchie enfant inattendue: %+v", child)
	}

	parent, err := service.GetItem(context.Background(), "owner", "parent")
	if err != nil {
		t.Fatal(err)
	}

	if !parent.IsParent {
		t.Fatalf("parent non marqué comme parent: %+v", parent)
	}

	if _, err = service.SetItemParent(
		context.Background(),
		"owner",
		"parent",
		"child",
		1,
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("cycle accepté: %v", err)
	}

	child, err = service.SetItemParent(context.Background(), "owner", "child", "", child.Version)
	if err != nil || child.ParentID != "" || child.Depth != 0 {
		t.Fatalf("détachement invalide: %+v, %v", child, err)
	}
}

func (m *organizationMemory) UpdateItem(_ context.Context, v Item) error {
	current, ok := m.items[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	m.items[v.ID] = v

	return nil
}

func (m *organizationMemory) BulkUpdateItems(_ context.Context, items []Item) error {
	for _, item := range items {
		current, ok := m.items[item.ID]
		if !ok || current.OwnerID != item.OwnerID {
			return domain.ErrNotFound
		}

		if current.IsArchived() {
			return domain.ErrArchived
		}

		if current.Version+1 != item.Version {
			return domain.ErrConflict
		}
	}

	for _, item := range items {
		m.items[item.ID] = item
	}

	return nil
}

func TestOrganizationServiceBulkUpdateValidatesAndAppliesSelectionAtomically(t *testing.T) {
	closedStatus := "Terminé"
	priority := CustomValue{Type: FieldSelect, Option: "Haute"}
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {
				ID: "list", OwnerID: "owner", Name: "Liste", Domain: "tasks", Version: 1,
				Statuses: []ListStatus{{ID: "done", Name: closedStatus, Group: StatusDone}},
			},
		},
		items: map[string]Item{
			"one": {
				ID:      "one",
				ListID:  "list",
				OwnerID: "owner",
				Type:    "task",
				Title:   "Premier",
				Status:  "À faire",
				Version: 1,
			},
			"two": {
				ID:      "two",
				ListID:  "list",
				OwnerID: "owner",
				Type:    "task",
				Title:   "Deuxième",
				Status:  "À faire",
				Version: 1,
			},
		},
		fields: map[string]FieldDefinition{
			"priority": {
				ID: "priority", ListID: "list", OwnerID: "owner", Name: "Priorité", Type: FieldSelect,
				Options: []string{"Basse", "Haute"}, Version: 1,
			},
		},
	}
	service := NewOrganizationService(repo, organizationTestClock{})
	changes := ItemBulkChanges{
		Type: &[]string{"bug"}[0], Status: &closedStatus,
		Fields: map[string]*CustomValue{"priority": &priority},
	}

	results, err := service.BulkUpdateItems(context.Background(), "owner", "list", []ItemVersion{
		{ID: "one", Version: 1, Order: intPointer(2048)},
		{ID: "two", Version: 1, Order: intPointer(3072)},
	}, changes)
	if err != nil {
		t.Fatalf("bulk update failed: %v", err)
	}

	if len(results) != 2 || results[0].Before.Version != 1 || results[0].Updated.Version != 2 {
		t.Fatalf("unexpected bulk results: %+v", results)
	}

	for _, id := range []string{"one", "two"} {
		item := repo.items[id]
		if item.Type != "bug" || item.Status != closedStatus || item.Fields["priority"].Option != "Haute" ||
			item.CompletedAt == nil {
			t.Fatalf("bulk fields not applied to %s: %+v", id, item)
		}
	}

	if repo.items["one"].Order != 2048 || repo.items["two"].Order != 3072 {
		t.Fatalf("per-item order values not applied: %+v %+v", repo.items["one"], repo.items["two"])
	}
}

func TestOrganizationServiceBulkUpdateRejectsStaleSelectionWithoutPartialWrite(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste", Domain: "tasks", Version: 1},
		},
		items: map[string]Item{
			"one": {ID: "one", ListID: "list", OwnerID: "owner", Type: "task", Title: "Premier", Version: 1},
			"two": {ID: "two", ListID: "list", OwnerID: "owner", Type: "task", Title: "Deuxième", Version: 1},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})
	title := "Modifié"

	_, err := service.BulkUpdateItems(context.Background(), "owner", "list", []ItemVersion{
		{ID: "one", Version: 1}, {ID: "two", Version: 2},
	}, ItemBulkChanges{Title: &title})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}

	if repo.items["one"].Title != "Premier" || repo.items["one"].Version != 1 {
		t.Fatalf("bulk conflict partially updated the selection: %+v", repo.items["one"])
	}
}

func TestOrganizationServiceBulkUpdateAllowsOrderOnlyChanges(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste", Domain: "tasks", Version: 1},
		},
		items: map[string]Item{
			"one": {
				ID:      "one",
				ListID:  "list",
				OwnerID: "owner",
				Type:    "task",
				Title:   "Premier",
				Order:   1024,
				Version: 1,
			},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	results, err := service.BulkUpdateItems(context.Background(), "owner", "list", []ItemVersion{
		{ID: "one", Version: 1, Order: intPointer(2048)},
	}, ItemBulkChanges{})
	if err != nil {
		t.Fatalf("order-only bulk update failed: %v", err)
	}

	if len(results) != 1 || results[0].Updated.Order != 2048 || results[0].Updated.Version != 2 {
		t.Fatalf("unexpected order-only result: %+v", results)
	}
}

func intPointer(value int) *int { return &value }

func TestSetItemParentValidatesCycleAndPreservesAttributes(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste", Version: 1, MaxItemDepth: 2},
		},
		items: map[string]Item{
			"parent":     {ID: "parent", ListID: "list", OwnerID: "owner", Version: 1},
			"grandchild": {ID: "grandchild", ListID: "list", OwnerID: "owner", ParentID: "child", Version: 1},
			"leaf":       {ID: "leaf", ListID: "list", OwnerID: "owner", Version: 1},
			"child": {
				ID:      "child",
				ListID:  "list",
				OwnerID: "owner",
				Version: 1,
				Type:    "custom",
				Title:   "Conserver",
				Fields:  map[string]CustomValue{"note": {Type: FieldText, Text: "ok"}},
			},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	child, err := service.SetItemParent(context.Background(), "owner", "child", "parent", 1)
	if err != nil {
		t.Fatal(err)
	}

	if child.ParentID != "parent" || child.Title != "Conserver" || child.Type != "custom" ||
		child.Fields["note"].Text != "ok" ||
		child.Version != 2 {
		t.Fatalf("parent mutation lost item attributes: %+v", child)
	}

	if _, err = service.SetItemParent(
		context.Background(),
		"owner",
		"parent",
		"child",
		1,
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("cycle accepted: %v", err)
	}

	if _, err = service.SetItemParent(
		context.Background(), "owner", "leaf", "grandchild", 1,
	); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("configured max depth ignored: %v", err)
	}
}

func TestOrganizationServiceRejectsStaleGitHubIssueProjectionAcrossInstances(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Dev", Domain: "follow_up_list", Version: 1},
		},
		items: map[string]Item{
			"item": {
				ID: "item", OwnerID: "owner", ListID: "list", Type: "task", Title: "Newest source",
				Description: "Newest body", Status: "Done", Version: 4, GitHubIssueSourceVersion: 3,
			},
		},
		fields: map[string]FieldDefinition{},
	}
	instanceA := NewOrganizationService(repo, organizationTestClock{})
	instanceB := NewOrganizationService(repo, organizationTestClock{})

	// Instance A has passed its IssueLink recheck, then instance B has
	// committed the newer source snapshot and card. A now reads that latest
	// card, so the ordinary item-version CAS alone would not catch stale input.
	staleProjection := repo.items["item"]
	staleProjection.Title = "Old source"
	staleProjection.Description = "Old body"
	staleProjection.Status = "Open"

	staleProjection.GitHubIssueSourceVersion = 2
	if _, err := instanceA.UpdateItem(context.Background(), staleProjection); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale source snapshot was not rejected: %v", err)
	}

	stored := repo.items["item"]
	if stored.Title != "Newest source" || stored.Description != "Newest body" ||
		stored.Status != "Done" || stored.GitHubIssueSourceVersion != 3 {
		t.Fatalf("stale source snapshot replaced newer card: %+v", stored)
	}

	// A normal Girdra edit does not send the internal marker and must retain it.
	stored.Title = "Girdra edit"
	stored.Version = 4
	stored.GitHubIssueSourceVersion = 0

	updated, err := instanceB.UpdateItem(context.Background(), stored)
	if err != nil {
		t.Fatal(err)
	}

	if updated.GitHubIssueSourceVersion != 3 {
		t.Fatalf("Girdra edit erased provider snapshot marker: %+v", updated)
	}
}

type memorySourceResolver struct {
	sources map[ResourceRef]ResolvedSource
}

func (r *memorySourceResolver) ResolveSource(_ context.Context, _ string, ref ResourceRef) (ResolvedSource, error) {
	value, ok := r.sources[ref]
	if !ok {
		return ResolvedSource{Available: false}, nil
	}

	return value, nil
}

func TestOrganizationReadResolvesCurrentSourceAndUnavailableState(t *testing.T) {
	ref := ResourceRef{Domain: "purchases", ID: "purchase-1"}
	amount := int64(12450)
	budgetMax := int64(18000)
	occurredAt := time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC)
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Achats", Domain: "purchases",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{
			"item": {
				ID:       "item",
				OwnerID:  "owner",
				ListID:   "system:achats",
				Title:    "Mutable local",
				Resource: &ref,
				Version:  1,
			},
		},
		fields: map[string]FieldDefinition{},
	}
	resolver := &memorySourceResolver{sources: map[ResourceRef]ResolvedSource{
		ref: {
			Available: true, Title: "Titre courant", Status: "ordered",
			Amount: &amount, Date: &occurredAt,
			Fields: map[string]CustomValue{
				"budgetMaxCents": {Type: FieldAmount, Amount: &budgetMax},
			},
		},
	}}
	service := NewOrganizationService(repo, organizationTestClock{}, resolver)

	items, err := service.ListItems(context.Background(), "owner", "system:achats", OrganizationFilter{})
	if err != nil || len(items) != 1 || items[0].Source == nil || items[0].Source.Title != "Titre courant" {
		t.Fatalf("source not resolved: items=%+v err=%v", items, err)
	}

	if got := items[0].Fields["system:achats:amountCents"]; got.Type != FieldAmount ||
		got.Amount == nil || *got.Amount != 12450 {
		t.Fatalf("amount field not projected in cents: %+v", got)
	}

	if got := items[0].Fields["system:achats:occurredAt"]; got.Type != FieldDate ||
		got.Date == nil || !got.Date.Equal(occurredAt) {
		t.Fatalf("date field not projected: %+v", got)
	}

	if got := items[0].Fields["system:achats:budgetMaxCents"]; got.Type != FieldAmount ||
		got.Amount == nil || *got.Amount != budgetMax {
		t.Fatalf("source-specific financial field not projected: %+v", got)
	}

	if len(repo.items["item"].Fields) != 0 {
		t.Fatalf("read projection was persisted on the source item: %+v", repo.items["item"].Fields)
	}

	resolver.sources[ref] = ResolvedSource{Available: true, Archived: true, Title: "Archivé"}

	item, err := service.GetItem(context.Background(), "owner", "item")
	if err != nil || item.Source == nil || !item.Source.Archived || item.Source.Title != "Archivé" {
		t.Fatalf("source mutation/archive not reflected: item=%+v err=%v", item, err)
	}

	delete(resolver.sources, ref)

	item, err = service.GetItem(context.Background(), "owner", "item")
	if err != nil || item.Source == nil || item.Source.Available {
		t.Fatalf("missing source should be unavailable: item=%+v err=%v", item, err)
	}
}

func TestOrganizationReadResolvesRelationFieldWithoutReplacingIdentity(t *testing.T) {
	ref := ResourceRef{Domain: "patrimony", ID: "asset-1"}
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Suivi", Domain: "follow_up_list",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{"item": {
			ID: "item", OwnerID: "owner", ListID: "list", Title: "Suivi", Type: "task", Version: 1,
			Fields: map[string]CustomValue{"asset": {
				Type: FieldRelation, Relation: &RelationValue{Domain: ref.Domain, ID: ref.ID},
			}},
		}},
		fields: map[string]FieldDefinition{},
	}
	resolver := &memorySourceResolver{sources: map[ResourceRef]ResolvedSource{
		ref: {Available: true, Title: "Maison"},
	}}

	items, err := NewOrganizationService(repo, organizationTestClock{}, resolver).
		ListItems(context.Background(), "owner", "list", OrganizationFilter{})
	if err != nil || len(items) != 1 {
		t.Fatalf("ListItems() = %+v, %v", items, err)
	}

	relation := items[0].Fields["asset"].Relation
	if relation == nil || relation.Domain != ref.Domain || relation.ID != ref.ID ||
		relation.Label != "Maison" || relation.Available == nil || !*relation.Available {
		t.Fatalf("relation projection lost identity or label: %+v", relation)
	}
}

func TestItemRejectsMalformedRelationFieldValue(t *testing.T) {
	item := Item{
		ID: "item", ListID: "list", OwnerID: "owner", Type: "task", Title: "Suivi", Version: 1,
		Fields: map[string]CustomValue{"relation": {
			Type: FieldRelation, Relation: &RelationValue{Domain: "patrimony", ID: " "},
		}},
	}
	if err := item.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("malformed relation accepted: %v", err)
	}
}

func TestOrganizationReadResolvesLegacyFollowUpListReference(t *testing.T) {
	ref := ResourceRef{Domain: "follow_up_list", ID: "legacy-purchases"}
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"system": {
			ID: "system", OwnerID: "owner", Name: "Achats", Domain: "purchases",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{
			"legacy-item": {
				ID: "legacy-item", OwnerID: "owner", ListID: "system", Type: "resource",
				Resource: &ref, Version: 1,
			},
		},
		fields: map[string]FieldDefinition{},
	}
	resolver := &memorySourceResolver{sources: map[ResourceRef]ResolvedSource{
		ref: {Available: true, Title: "Achats et devis"},
	}}
	service := NewOrganizationService(repo, organizationTestClock{}, resolver)

	items, err := service.ListItems(context.Background(), "owner", "system", OrganizationFilter{})
	if err != nil || len(items) != 1 || items[0].Source == nil ||
		!items[0].Source.Available || items[0].Source.Title != "Achats et devis" {
		t.Fatalf("legacy follow-up list was not resolved: items=%+v err=%v", items, err)
	}
}

func TestCreateItemRejectsWrongOwnerAndReferenceDomain(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Achats", Domain: "purchases",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	_, err := service.CreateItem(context.Background(), "other-owner", "list", Item{
		Type: "resource", Title: "X", Resource: &ResourceRef{Domain: "purchases", ID: "id"},
	})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign list owner accepted: %v", err)
	}

	_, err = service.CreateItem(context.Background(), "owner", "list", Item{
		Type: "resource", Title: "X", Resource: &ResourceRef{Domain: "quotes", ID: "id"},
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("cross-domain source accepted: %v", err)
	}
}

func TestRelationProjectionIsNeverPersisted(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Maison", Domain: "maintenance",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})
	available, archived := true, false

	created, err := service.CreateItem(context.Background(), "owner", "list", Item{
		Type: "task", Title: "Nettoyage",
		Fields: map[string]CustomValue{"field": {
			Type: FieldRelation, Relation: &RelationValue{
				Domain: "patrimony", ID: "pat-1", Label: "Maison", Available: &available, Archived: &archived,
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if created.PublicID != "HS-1" {
		t.Fatalf("public ID not assigned by repository: %+v", created)
	}

	stored := repo.items[created.ID].Fields["field"].Relation
	if stored == nil || stored.Domain != "patrimony" || stored.ID != "pat-1" ||
		stored.Label != "" || stored.Available != nil || stored.Archived != nil {
		t.Fatalf("relation projection persisted: %+v", stored)
	}
}

func TestListFieldsProjectsStandardPropertiesWithoutSeeding(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Maison", Domain: "follow_up_list",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	for range 2 {
		fields, err := service.ListFields(context.Background(), "owner", "list", OrganizationFilter{})
		if err != nil || len(fields) != 2 {
			t.Fatalf("fields = %+v, err = %v", fields, err)
		}

		fieldsByID := make(map[string]FieldDefinition, len(fields))
		for _, field := range fields {
			fieldsByID[field.ID] = field
		}

		if tags := fieldsByID[standardTagsFieldID("list")]; tags.Type != FieldTags || tags.Name != "Tags" {
			t.Fatalf("standard tags field = %+v", tags)
		}

		if priority := fieldsByID[standardPriorityFieldID("list")]; priority.Type != FieldSelect ||
			priority.Name != "Priorité" || !reflect.DeepEqual(priority.Options, standardPriorityOptions) {
			t.Fatalf("standard priority field = %+v", priority)
		}
	}

	if len(repo.fields) != 0 {
		t.Fatalf("standard properties created %d field documents", len(repo.fields))
	}

	if _, err := service.CreateField(context.Background(), "owner", "list", FieldDefinition{
		Name: "Tags personnalisés", Type: FieldTags,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("creating a second tags field was not rejected: %v", err)
	}
}

func TestStandardPriorityDefinitionCannotBeReconfiguredOrArchived(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Maison", Domain: "tasks",
			Visibility: VisibilityPrivate, Version: 1,
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	_, err := service.ListFields(context.Background(), "owner", "list", OrganizationFilter{})
	if err != nil {
		t.Fatal(err)
	}

	priority, err := service.GetField(context.Background(), "owner", standardPriorityFieldID("list"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.UpdateField(context.Background(), FieldDefinition{
		ID: priority.ID, ListID: priority.ListID, OwnerID: priority.OwnerID, Name: "Niveau",
		Type: FieldSelect, Options: []string{"Haute"}, Version: priority.Version,
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("reconfiguring the standard priority should fail: %v", err)
	}

	if _, err = service.ArchiveField(
		context.Background(),
		"owner",
		priority.ID,
		priority.Version,
		false,
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("archiving the standard priority should fail: %v", err)
	}
}

func TestListFieldsDoesNotDependOnPersistedStandardDefinitions(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {
				ID:         "list",
				OwnerID:    "owner",
				Name:       "Maison",
				Domain:     "tasks",
				Visibility: VisibilityPrivate,
				Version:    1,
			},
		},
		items: map[string]Item{},
		fields: map[string]FieldDefinition{
			standardPriorityFieldID("list"): {
				ID:      standardPriorityFieldID("list"),
				ListID:  "list",
				OwnerID: "owner",
				Name:    "Ancien",
				Type:    FieldSelect,
				Version: 1,
			},
		},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	fields, err := service.ListFields(context.Background(), "owner", "list", OrganizationFilter{})
	if err != nil || len(fields) != 2 || fields[0].Name != "Priorité" ||
		!reflect.DeepEqual(fields[0].Options, standardPriorityOptions) {
		t.Fatalf("fields=%+v err=%v", fields, err)
	}

	if repo.fields[standardPriorityFieldID("list")].Name != "Ancien" {
		t.Fatal("read modified persisted definitions")
	}
}

func TestTagsValuesAreCanonicalAndCannotRemoveTagsStillInUse(t *testing.T) {
	tagsField := FieldDefinition{
		ID: standardTagsFieldID("list"), ListID: "list", OwnerID: "owner", Name: "Tags",
		Type: FieldTags, Options: []string{"Urgent", "Maison"}, Provenance: "standard:tags", Version: 1,
	}
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {
				ID:         "list",
				OwnerID:    "owner",
				Name:       "Maison",
				Domain:     "follow_up_list",
				Visibility: VisibilityPrivate,
				Version:    1,
				TagOptions: []string{"Urgent", "Maison"},
			},
		},
		items:  map[string]Item{},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	item, err := service.CreateItem(context.Background(), "owner", "list", Item{
		Type: "task", Title: "Réparer", Fields: map[string]CustomValue{
			tagsField.ID: {Type: FieldTags, Options: []string{"Urgent", "Maison"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Maison", "Urgent"}

	got := repo.items[item.ID].Fields[tagsField.ID].Options
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("tags were not normalized as an unordered set: got %v, want %v", got, want)
	}

	_, err = service.UpdateField(context.Background(), FieldDefinition{
		ID: tagsField.ID, ListID: "list", OwnerID: "owner", Name: "Tags", Type: FieldTags,
		Options: []string{"Maison"}, Version: 1,
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("removing an in-use tag should conflict: %v", err)
	}
}

func (m *organizationMemory) CreateFieldDefinition(_ context.Context, v FieldDefinition) error {
	m.fields[v.ID] = v

	return nil
}

func (m *organizationMemory) GetFieldDefinition(_ context.Context, owner, id string) (FieldDefinition, error) {
	v, ok := m.fields[id]
	if !ok || v.OwnerID != owner {
		return FieldDefinition{}, domain.ErrNotFound
	}

	return v, nil
}

func (m *organizationMemory) ListFieldDefinitions(
	_ context.Context,
	owner, listID string,
	f OrganizationFilter,
) ([]FieldDefinition, error) {
	out := []FieldDefinition{}

	for _, v := range m.fields {
		if v.OwnerID == owner && v.ListID == listID && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}

		return out[i].ID < out[j].ID
	})

	return out, nil
}

func (m *organizationMemory) UpdateFieldDefinition(_ context.Context, v FieldDefinition) error {
	current, ok := m.fields[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	m.fields[v.ID] = v

	return nil
}

type organizationTestClock struct{}

func (organizationTestClock) Now() time.Time { return time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC) }

func TestOrganizationServiceCRUDArchiveIsolationAndConflicts(t *testing.T) {
	repo := &organizationMemory{
		lists:  map[string]OrganizationList{},
		items:  map[string]Item{},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	list, err := service.CreateList(
		context.Background(),
		"owner-a",
		OrganizationList{Name: "Achats", Domain: "purchases"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.GetList(context.Background(), "owner-b", list.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("isolation liste: %v", err)
	}

	updated, err := service.UpdateList(
		context.Background(),
		OrganizationList{
			ID:         list.ID,
			OwnerID:    "owner-a",
			Name:       "Achats modifiés",
			Domain:     "purchases",
			Version:    1,
			Visibility: VisibilityPrivate,
		},
	)
	if err != nil || updated.Version != 2 {
		t.Fatalf("mise à jour liste: %+v %v", updated, err)
	}

	if _, err := service.UpdateList(
		context.Background(),
		OrganizationList{
			ID:         list.ID,
			OwnerID:    "owner-a",
			Name:       "collision",
			Domain:     "purchases",
			Version:    1,
			Visibility: VisibilityPrivate,
		},
	); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflit liste: %v", err)
	}

	item, err := service.CreateItem(
		context.Background(),
		"owner-a",
		list.ID,
		Item{Type: "task", Title: "Choisir", Fields: map[string]CustomValue{}},
	)
	if err != nil {
		t.Fatal(err)
	}

	if items, err := service.ListItems(
		context.Background(),
		"owner-a",
		list.ID,
		OrganizationFilter{},
	); err != nil ||
		len(items) != 1 {
		t.Fatalf("liste items: %v %+v", err, items)
	}

	if _, err := service.UpdateItem(
		context.Background(),
		Item{
			ID:      item.ID,
			ListID:  list.ID,
			OwnerID: "owner-a",
			Type:    "task",
			Title:   "Choisi",
			Fields:  map[string]CustomValue{},
			Version: 1,
		},
	); err != nil {
		t.Fatalf("mise à jour item: %v", err)
	}

	field, err := service.CreateField(
		context.Background(),
		"owner-a",
		list.ID,
		FieldDefinition{Name: "Budget", Type: FieldAmount},
	)
	if err != nil {
		t.Fatal(err)
	}

	if fields, err := service.ListFields(
		context.Background(),
		"owner-a",
		list.ID,
		OrganizationFilter{},
	); err != nil ||
		len(fields) != 3 {
		t.Fatalf("liste champs: %v %+v", err, fields)
	}

	if _, err := service.UpdateField(
		context.Background(),
		FieldDefinition{
			ID:      field.ID,
			ListID:  list.ID,
			OwnerID: "owner-a",
			Name:    "Budget total",
			Type:    FieldAmount,
			Version: 1,
		},
	); err != nil {
		t.Fatalf("mise à jour champ: %v", err)
	}

	if _, err := service.GetField(context.Background(), "owner-b", field.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("isolation champ: %v", err)
	}

	if _, err := service.UpdateItem(
		context.Background(),
		Item{ID: item.ID, ListID: list.ID, OwnerID: "owner-a", Type: "task", Title: "Choisi", Version: 0},
	); err == nil {
		t.Fatal("version item invalide acceptée")
	}

	archived, err := service.ArchiveItem(context.Background(), "owner-a", item.ID, 2, false)
	if err != nil || !archived.IsArchived() {
		t.Fatalf("archivage item: %+v %v", archived, err)
	}

	restored, err := service.ArchiveItem(context.Background(), "owner-a", item.ID, 3, true)
	if err != nil || restored.IsArchived() {
		t.Fatalf("restauration item: %+v %v", restored, err)
	}

	archivedField, err := service.ArchiveField(context.Background(), "owner-a", field.ID, 2, false)
	if err != nil || !archivedField.IsArchived() {
		t.Fatalf("archivage champ: %+v %v", archivedField, err)
	}
}

func TestOrganizationServiceUpdateItemChecksSourceAndTargetCapabilities(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"projected": {
				ID:         "projected",
				OwnerID:    "owner",
				Name:       "Projection",
				Version:    1,
				Capability: ListCapabilityProjected,
			},
			"managed-a": {
				ID:         "managed-a",
				OwnerID:    "owner",
				Name:       "Gérée A",
				Version:    1,
				Capability: ListCapabilityManaged,
			},
			"managed-b": {
				ID:         "managed-b",
				OwnerID:    "owner",
				Name:       "Gérée B",
				Version:    1,
				Capability: ListCapabilityManaged,
			},
		},
		items: map[string]Item{
			"projected-item": {
				ID:      "projected-item",
				ListID:  "projected",
				OwnerID: "owner",
				Type:    "task",
				Title:   "Projection",
				Version: 1,
			},
			"managed-item": {
				ID:      "managed-item",
				ListID:  "managed-a",
				OwnerID: "owner",
				Type:    "task",
				Title:   "Déplacement",
				Version: 1,
			},
		},
		fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	_, err := service.UpdateItem(context.Background(), Item{
		ID: "projected-item", ListID: "managed-a", OwnerID: "owner", Type: "task", Title: "Contournement", Version: 1,
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("mise à jour depuis une liste projetée acceptée: %v", err)
	}

	if got := repo.items["projected-item"]; got.ListID != "projected" || got.Title != "Projection" || got.Version != 1 {
		t.Fatalf("l'item projeté a été modifié: %+v", got)
	}

	updated, err := service.UpdateItem(context.Background(), Item{
		ID:      "managed-item",
		ListID:  "managed-b",
		OwnerID: "owner",
		Type:    "task",
		Title:   "Déplacé",
		Status:  "Non commencé",
		Version: 1,
	})
	if err != nil {
		t.Fatalf("déplacement entre listes gérées refusé: %v", err)
	}

	if updated.ListID != "managed-b" || updated.Title != "Déplacé" || updated.Version != 2 {
		t.Fatalf("résultat de déplacement inattendu: %+v", updated)
	}
}

func TestOrganizationServiceAppliesFieldDefaultsAndValidatesDefinedValues(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {
				ID: "list", OwnerID: "owner", Name: "Travail", Domain: "follow_up_list",
				Visibility: VisibilityPrivate, Version: 1,
			},
		},
		items: map[string]Item{},
		fields: map[string]FieldDefinition{
			"priority": {
				ID: "priority", OwnerID: "owner", ListID: "list", Name: "Priorité",
				Type: FieldSelect, Options: []string{"Basse", "Haute"}, Version: 1,
				Default: &CustomValue{Type: FieldSelect, Option: "Basse"},
			},
		},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	created, err := service.CreateItem(context.Background(), "owner", "list", Item{
		Type: "task", Title: "Préparer la réunion",
	})
	if err != nil {
		t.Fatalf("création avec valeur par défaut refusée: %v", err)
	}

	if got := created.Fields["priority"]; got.Type != FieldSelect || got.Option != "Basse" {
		t.Fatalf("valeur par défaut absente ou mal typée: %+v", got)
	}

	_, err = service.CreateItem(context.Background(), "owner", "list", Item{
		Type: "task", Title: "Tâche invalide",
		Fields: map[string]CustomValue{
			"priority": {Type: FieldSelect, Option: "Inconnue"},
		},
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("choix hors définition accepté: %v", err)
	}
}
