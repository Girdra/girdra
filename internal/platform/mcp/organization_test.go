package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/mcpauth"
	"girdra.dev/girdra/internal/productivity"
)

type organizationMCPRepo struct {
	lists map[string]productivity.OrganizationList
	items map[string]productivity.Item
	links map[string]productivity.ItemLink
}

func (r *organizationMCPRepo) CreateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
	r.lists[v.ID] = v

	return nil
}

func (r *organizationMCPRepo) GetOrganizationList(
	_ context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	v, ok := r.lists[id]
	if !ok || v.OwnerID != owner {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationMCPRepo) ListOrganizationLists(
	_ context.Context,
	owner string,
	_ productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	out := []productivity.OrganizationList{}

	for _, v := range r.lists {
		if v.OwnerID == owner {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationMCPRepo) UpdateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
	current, ok := r.lists[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.lists[v.ID] = v

	return nil
}

func (r *organizationMCPRepo) CreateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (*organizationMCPRepo) NextItemPublicID(context.Context, string) (string, error) {
	return "HS-1", nil
}

func (r *organizationMCPRepo) GetItem(_ context.Context, owner, id string) (productivity.Item, error) {
	item, ok := r.items[id]
	if !ok || item.OwnerID != owner {
		return productivity.Item{}, domain.ErrNotFound
	}

	return item, nil
}

func (r *organizationMCPRepo) GetItemsByIDs(
	_ context.Context,
	owner string,
	ids []string,
) ([]productivity.Item, error) {
	items := make([]productivity.Item, 0, len(ids))
	for _, id := range ids {
		item, ok := r.items[id]
		if !ok || item.OwnerID != owner {
			return nil, domain.ErrNotFound
		}

		items = append(items, item)
	}

	return items, nil
}

func (r *organizationMCPRepo) ListItems(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	items := []productivity.Item{}
	for _, item := range r.items {
		if item.OwnerID == owner && item.ListID == listID {
			items = append(items, item)
		}
	}

	return items, nil
}

func (r *organizationMCPRepo) UpdateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (r *organizationMCPRepo) BulkUpdateItems(_ context.Context, items []productivity.Item) error {
	for _, item := range items {
		current, ok := r.items[item.ID]
		if !ok || current.OwnerID != item.OwnerID || current.Version+1 != item.Version {
			return domain.ErrConflict
		}
	}

	for _, item := range items {
		r.items[item.ID] = item
	}

	return nil
}

func (r *organizationMCPRepo) CreateFieldDefinition(context.Context, productivity.FieldDefinition) error {
	return nil
}

func (r *organizationMCPRepo) GetFieldDefinition(
	context.Context,
	string,
	string,
) (productivity.FieldDefinition, error) {
	return productivity.FieldDefinition{}, domain.ErrNotFound
}

func (r *organizationMCPRepo) ListFieldDefinitions(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return nil, nil
}

func (r *organizationMCPRepo) UpdateFieldDefinition(context.Context, productivity.FieldDefinition) error {
	return nil
}

func (r *organizationMCPRepo) CreateItemLink(_ context.Context, value productivity.ItemLink) error {
	if r.links == nil {
		r.links = map[string]productivity.ItemLink{}
	}

	r.links[value.ID] = value

	return nil
}

func (r *organizationMCPRepo) CreateItemLinkWithCycleCheck(
	ctx context.Context,
	value productivity.ItemLink,
	validate func(context.Context) error,
) error {
	if err := validate(ctx); err != nil {
		return err
	}

	return r.CreateItemLink(ctx, value)
}

func (r *organizationMCPRepo) GetItemLink(
	_ context.Context, owner, id string,
) (productivity.ItemLink, error) {
	value, ok := r.links[id]
	if !ok || value.OwnerID != owner {
		return productivity.ItemLink{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *organizationMCPRepo) ListItemLinks(
	_ context.Context, owner, itemID string,
) ([]productivity.ItemLink, error) {
	result := []productivity.ItemLink{}

	for _, value := range r.links {
		if value.OwnerID != owner || value.ArchivedAt != nil ||
			(value.ItemID != itemID && value.TargetItemID != itemID) {
			continue
		}

		if value.ItemID != itemID {
			value.Inverse = true
			value.ItemID, value.TargetItemID = itemID, value.ItemID
		}

		result = append(result, value)
	}

	return result, nil
}

func (r *organizationMCPRepo) ListItemLinkHistory(
	_ context.Context, owner, itemID string,
) ([]productivity.ItemLinkHistory, error) {
	result := []productivity.ItemLinkHistory{}

	for _, value := range r.links {
		if value.OwnerID == owner && (value.ItemID == itemID || value.TargetItemID == itemID) {
			result = append(result, value.History...)
		}
	}

	return result, nil
}

func (r *organizationMCPRepo) ListBlockingItemLinks(
	_ context.Context, owner string,
) ([]productivity.ItemLink, error) {
	result := []productivity.ItemLink{}

	for _, value := range r.links {
		if value.OwnerID == owner && value.Kind == productivity.ItemLinkBlocks && value.ArchivedAt == nil {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *organizationMCPRepo) UpdateItemLink(
	_ context.Context, value productivity.ItemLink, expected uint64,
) error {
	current, ok := r.links[value.ID]
	if !ok || current.OwnerID != value.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version != expected {
		return domain.ErrConflict
	}

	r.links[value.ID] = value

	return nil
}

func (r *organizationMCPRepo) UpdateItemLinkWithCycleCheck(
	ctx context.Context,
	value productivity.ItemLink,
	expected uint64,
	validate func(context.Context) error,
) error {
	if err := validate(ctx); err != nil {
		return err
	}

	return r.UpdateItemLink(ctx, value, expected)
}

type organizationMCPSourceResolver struct{}

func (organizationMCPSourceResolver) ResolveSource(
	_ context.Context, _ string, _ productivity.ResourceRef,
) (productivity.ResolvedSource, error) {
	return productivity.ResolvedSource{Available: true, Title: "Titre métier MCP"}, nil
}

func TestOrganizationMCPScopesIsolationAndVersion(t *testing.T) {
	repo := &organizationMCPRepo{
		lists: map[string]productivity.OrganizationList{},
		items: map[string]productivity.Item{},
	}
	service := withTestSecurityAudit(NewCutoverRuntime(nil, nil, nil, nil, nil)).
		WithOrganization(productivity.NewOrganizationService(
			repo, productivityMCPClock{}, organizationMCPSourceResolver{},
		))

	denied := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_create_list",
		`{"name":"Privée","description":"","domain":"purchases","icon":"","color":"","visibility":"private","sharedWith":[]}`,
	)
	if !strings.Contains(denied, "girdra.write") {
		t.Fatalf("scope écriture non appliqué: %s", denied)
	}

	created := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_create_list",
		`{"name":"Achats","description":"","domain":"purchases","icon":"","color":"","visibility":"private","sharedWith":[],"commands":[{"id":"open","label":"Ouvrir","kind":"open-list"}]}`,
	)
	if strings.Contains(created, "isError") || len(repo.lists) != 1 {
		t.Fatalf("création échouée: %s", created)
	}

	for _, list := range repo.lists {
		if len(list.Commands) != 1 || list.Commands[0].ID != "open" {
			t.Fatalf("commande transmise par MCP incorrecte: %+v", list.Commands)
		}
	}

	var list productivity.OrganizationList
	for _, v := range repo.lists {
		list = v
	}

	createdItem := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_create_item",
		`{"listId":"`+list.ID+`","type":"resource","title":"Copie éventuelle","description":"","status":"todo","order":0,"dueAt":"2026-11-15T09:30:00Z","owner":"","sourceRef":{"domain":"purchases","id":"purchase-1"}}`,
	)
	if strings.Contains(createdItem, "isError") {
		t.Fatalf("création de lien MCP échouée: %s", createdItem)
	}

	for _, item := range repo.items {
		if item.DueAt == nil || !item.DueAt.Equal(time.Date(2026, 11, 15, 9, 30, 0, 0, time.UTC)) {
			t.Fatalf("dueAt non transmis par MCP: %+v", item)
		}
	}

	readItems := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_list_items",
		`{"listId":"`+list.ID+`"}`,
	)
	if !strings.Contains(readItems, "Titre métier MCP") || !strings.Contains(readItems, "sourceRef") {
		t.Fatalf("MCP read did not reuse source resolution: %s", readItems)
	}

	aggregateRead := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_items",
		`{"operation":"list_items","input":{"listId":"`+list.ID+`"}}`,
	)
	if strings.Contains(aggregateRead, "isError") ||
		!strings.Contains(aggregateRead, "Titre métier MCP") {
		t.Fatalf("outil groupé MCP n’a pas relayé la lecture typée : %s", aggregateRead)
	}

	invalidOperation := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_items",
		`{"operation":"delete_item","input":{}}`,
	)
	if !strings.Contains(invalidOperation, "isError") {
		t.Fatalf("operation inconnue acceptée par le schéma MCP : %s", invalidOperation)
	}

	writeDenied := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_items",
		`{"operation":"create_item","input":{"listId":"`+list.ID+`","type":"task","title":"Interdit","description":"","status":"todo","order":0,"owner":""}}`,
	)
	if !strings.Contains(writeDenied, "isError") {
		t.Fatalf("outil groupé a permis une écriture avec le scope read : %s", writeDenied)
	}

	updated := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_update_list",
		`{"id":"`+list.ID+`","name":"Achats","description":"","domain":"purchases","icon":"","color":"","visibility":"private","sharedWith":[],"commands":[{"id":"open","label":"Ouvrir la liste","kind":"open-list","shortcut":"alt+n"}],"pullRequestClosingStatusId":"default:done","version":1}`,
	)
	if strings.Contains(updated, "isError") || repo.lists[list.ID].Commands[0].Shortcut != "alt+n" ||
		repo.lists[list.ID].PullRequestClosingStatusID != "default:done" {
		t.Fatalf("mise à jour des commandes MCP échouée: %s", updated)
	}

	read := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_list_lists",
		`{}`,
	)
	if !strings.Contains(read, "alt+n") {
		t.Fatalf("lecture des commandes via MCP échouée: %s", read)
	}

	hidden := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-b", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_list_lists",
		`{}`,
	)
	if strings.Contains(hidden, list.ID) {
		t.Fatalf("isolation non appliquée: %s", hidden)
	}

	archived := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_archive_list",
		`{"id":"`+list.ID+`","version":2}`,
	)
	if strings.Contains(archived, "isError") || !repo.lists[list.ID].IsArchived() {
		t.Fatalf("archivage échoué: %s", archived)
	}

	stale := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_restore_list",
		`{"id":"`+list.ID+`","version":2}`,
	)
	if !strings.Contains(stale, "conflit") && !strings.Contains(stale, "Conflict") &&
		!strings.Contains(stale, "conflict") {
		t.Fatalf("conflit non exposé: %s", stale)
	}
}

func TestItemLinksMCPShareOwnerAndVersionRules(t *testing.T) {
	repo := &organizationMCPRepo{
		lists: map[string]productivity.OrganizationList{},
		items: map[string]productivity.Item{
			"a": {ID: "a", OwnerID: "owner-a", ListID: "list-a", Title: "A"},
			"b": {ID: "b", OwnerID: "owner-a", ListID: "list-b", Title: "B"},
		},
		links: map[string]productivity.ItemLink{},
	}
	service := withTestSecurityAudit(
		NewCutoverRuntime(nil, nil, nil, nil, nil),
	).
		WithOrganization(productivity.NewOrganizationService(repo, productivityMCPClock{}))
	write := mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}}
	read := mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}}

	created := callMCPTool(t, service, write, "girdra_create_item_link",
		`{"itemId":"a","kind":"blocks","targetItemId":"b"}`)
	if strings.Contains(created, `"isError":true`) || len(repo.links) != 1 {
		t.Fatalf("création MCP du lien échouée: %s", created)
	}

	var link productivity.ItemLink
	for _, value := range repo.links {
		link = value
	}

	listed := callMCPTool(t, service, read, "girdra_list_item_links", `{"itemId":"b"}`)
	if strings.Contains(listed, `"isError":true`) || !strings.Contains(listed, `"inverse":true`) {
		t.Fatalf("projection inverse MCP incorrecte: %s", listed)
	}

	updated := callMCPTool(t, service, write, "girdra_update_item_link",
		`{"itemId":"a","linkId":"`+link.ID+`","kind":"blocks","targetItemId":"b","version":1}`)
	if strings.Contains(updated, `"isError":true`) || repo.links[link.ID].Version != 2 {
		t.Fatalf("mise à jour MCP versionnée échouée: %s", updated)
	}

	removed := callMCPTool(t, service, write, "girdra_archive_item_link",
		`{"itemId":"b","linkId":"`+link.ID+`","version":2}`)
	if strings.Contains(removed, `"isError":true`) || repo.links[link.ID].ArchivedAt == nil {
		t.Fatalf("retrait MCP depuis la cible échoué: %s", removed)
	}
}
