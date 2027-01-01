package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
)

func TestOrganizationHTTPViewTotalsAreScopedToActiveListItems(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	one, two, other := int64(1250), int64(250), int64(9000)
	repo.lists["list-1"] = productivity.OrganizationList{ID: "list-1", OwnerID: "development@local"}
	repo.items["one"] = productivity.Item{
		ID: "one", ListID: "list-1", OwnerID: "development@local", Status: "To do",
		Fields: map[string]productivity.CustomValue{"price": {Type: productivity.FieldAmount, Amount: &one}},
	}
	repo.items["two"] = productivity.Item{
		ID: "two", ListID: "list-1", OwnerID: "development@local", Status: "To do",
		Fields: map[string]productivity.CustomValue{"price": {Type: productivity.FieldAmount, Amount: &two}},
	}
	repo.items["elsewhere"] = productivity.Item{
		ID: "elsewhere", ListID: "other-list", OwnerID: "development@local", Status: "To do",
		Fields: map[string]productivity.CustomValue{"price": {Type: productivity.FieldAmount, Amount: &other}},
	}

	response, err := server.Client().Post(
		server.URL+"/api/v1/items/view-totals",
		"application/json",
		strings.NewReader(`{"listId":"list-1","itemIds":["one","two","elsewhere"],"columns":["field:price"],"groupBy":"status"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("view totals status=%d body=%s", response.StatusCode, body)
	}

	var result productivity.ViewTotals
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if total := result.Total["field:price"]; total.SumCents != 1500 || total.Count != 2 {
		t.Fatalf("total = %+v", total)
	}

	if total := result.Groups["To do"]["field:price"]; total.SumCents != 1500 || total.Count != 2 {
		t.Fatalf("group total = %+v", total)
	}
}

func TestOrganizationHTTPCompletesGenericItem(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	occurredAt := "2026-11-15T09:30:00Z"
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	repo.lists["list-1"] = productivity.OrganizationList{
		ID:      "list-1",
		OwnerID: "development@local",
		Version: 1,
		Statuses: []productivity.ListStatus{
			{Name: "To do", Group: productivity.StatusActive},
			{Name: "Done", Group: productivity.StatusDone},
		},
	}
	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "development@local",
		Type: "Task", Title: "Clear the filter", Status: "To do",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	response, err := server.Client().Post(
		server.URL+"/api/v1/items/item-1/complete",
		"application/json",
		strings.NewReader(`{"version":1,"occurredAt":"`+occurredAt+`"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("complete status=%d body=%s", response.StatusCode, body)
	}

	var result organizationItemBody
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if result.Status != "Done" || result.CompletedAt == nil || result.Version != 2 {
		t.Fatalf("unexpected completion response: %+v", result)
	}
}

func TestOrganizationListResponseExposesCapabilityAndProvenance(t *testing.T) {
	body := organizationListBodyOf(productivity.OrganizationList{
		ID: "system:allocations", Capability: productivity.ListCapabilityManaged,
		Provenance: "default_migration:v21",
	})
	if body.Capability != productivity.ListCapabilityManaged || body.Provenance != "default_migration:v21" {
		t.Fatalf("list response omitted explicit capability/provenance: %+v", body)
	}
}

func TestOrganizationHTTPUpdatesPullRequestClosingStatus(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	repo.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Name: "Development",
		Domain: "follow_up_list", Visibility: productivity.VisibilityPrivate, Version: 1,
		Statuses: []productivity.ListStatus{
			{ID: "doing", Name: "In progress", Group: productivity.StatusActive},
			{ID: "testing", Name: "In review", Group: productivity.StatusActive},
		},
	}

	request, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/lists/list-1",
		strings.NewReader(
			`{"name":"Development","description":"","domain":"follow_up_list","icon":"","color":"","visibility":"private","sharedWith":[],"pullRequestClosingStatusId":"testing","version":1}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("update status=%d body=%s", response.StatusCode, body)
	}

	var result organizationListBody
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if result.PullRequestClosingStatusID != "testing" || result.Version != 2 {
		t.Fatalf("pull request closing configuration was not returned: %+v", result)
	}
}

func TestRelationChoicesRequireBoundedSearch(t *testing.T) {
	server, _ := organizationHTTPServer(t)
	defer server.Close()

	response, err := server.Client().Get(server.URL + "/api/v1/relation-choices?domain=maintenance&q=a")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}

	var choices []relationChoice
	if err := json.NewDecoder(response.Body).Decode(&choices); err != nil {
		t.Fatal(err)
	}

	if len(choices) != 0 {
		t.Fatalf("short searches must not enumerate a catalogue: %+v", choices)
	}
}

func TestRelationChoicesSupportGenericItems(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	repo.lists["inventory"] = productivity.OrganizationList{
		ID: "inventory", OwnerID: "development@local", Name: "Inventaire", Version: 1,
	}
	repo.items["boiler"] = productivity.Item{
		ID: "boiler", PublicID: "HS-000123", OwnerID: "development@local", ListID: "inventory",
		Title: "Boiler", Type: "task", Version: 1,
	}

	response, err := server.Client().Get(server.URL + "/api/v1/relation-choices?domain=item&q=boiler")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}

	var choices []relationChoice
	if err := json.NewDecoder(response.Body).Decode(&choices); err != nil {
		t.Fatal(err)
	}

	if len(choices) != 1 || choices[0].ID != "boiler" || choices[0].Domain != "item" {
		t.Fatalf("generic item choices = %+v", choices)
	}

	response, err = server.Client().Get(server.URL + "/api/v1/relation-choices?domain=item&q=HS-000123")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if err = json.NewDecoder(response.Body).Decode(&choices); err != nil {
		t.Fatal(err)
	}

	if len(choices) != 1 || !strings.Contains(choices[0].Label, "Boiler") {
		t.Fatalf("recherche par identifiant public = %+v", choices)
	}
}

type organizationHTTPRepo struct {
	lists                         map[string]productivity.OrganizationList
	items                         map[string]productivity.Item
	fields                        map[string]productivity.FieldDefinition
	spaces                        map[string]productivity.Space
	folders                       map[string]productivity.Folder
	comments                      map[string]productivity.ItemComment
	links                         map[string]productivity.ItemLink
	createItemConflictAfterInsert bool
	hideIdempotencyLookupOnce     bool
}

func (r *organizationHTTPRepo) CreateItemComment(_ context.Context, v productivity.ItemComment) error {
	r.comments[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) GetItemComment(
	_ context.Context,
	owner, id string,
) (productivity.ItemComment, error) {
	value, ok := r.comments[id]
	if !ok || value.OwnerID != owner {
		return productivity.ItemComment{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *organizationHTTPRepo) CreateItemLink(_ context.Context, value productivity.ItemLink) error {
	if r.links == nil {
		r.links = map[string]productivity.ItemLink{}
	}

	r.links[value.ID] = value

	return nil
}

func (r *organizationHTTPRepo) CreateItemLinkWithCycleCheck(
	ctx context.Context,
	value productivity.ItemLink,
	validate func(context.Context) error,
) error {
	if err := validate(ctx); err != nil {
		return err
	}

	return r.CreateItemLink(ctx, value)
}

func (r *organizationHTTPRepo) GetItemLink(
	_ context.Context, owner, id string,
) (productivity.ItemLink, error) {
	value, ok := r.links[id]
	if !ok || value.OwnerID != owner {
		return productivity.ItemLink{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *organizationHTTPRepo) ListItemLinks(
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

func (r *organizationHTTPRepo) ListItemLinkHistory(
	_ context.Context, owner, itemID string,
) ([]productivity.ItemLinkHistory, error) {
	result := []productivity.ItemLinkHistory{}

	for _, link := range r.links {
		if link.OwnerID == owner && (link.ItemID == itemID || link.TargetItemID == itemID) {
			result = append(result, link.History...)
		}
	}

	return result, nil
}

func (r *organizationHTTPRepo) ListBlockingItemLinks(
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

func (r *organizationHTTPRepo) UpdateItemLink(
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

func (r *organizationHTTPRepo) UpdateItemLinkWithCycleCheck(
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

func (r *organizationHTTPRepo) ListItemComments(
	_ context.Context,
	owner, itemID, query string,
	archived bool,
	cursor string,
	limit int,
) (productivity.ItemCommentPage, error) {
	result := []productivity.ItemComment{}

	for _, comment := range r.comments {
		if comment.OwnerID != owner || comment.ItemID != itemID || comment.IsArchived() != archived {
			continue
		}

		if query != "" && !strings.Contains(strings.ToLower(comment.Body), strings.ToLower(query)) {
			continue
		}

		result = append(result, comment)
	}

	nextCursor := ""

	if cursor != "" {
		return productivity.ItemCommentPage{}, nil
	}

	if len(result) > limit {
		nextCursor = "next-page"
		result = result[:limit]
	}

	return productivity.ItemCommentPage{Items: result, NextCursor: nextCursor}, nil
}

func (r *organizationHTTPRepo) UpdateItemComment(_ context.Context, v productivity.ItemComment) error {
	current, ok := r.comments[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.comments[v.ID] = v

	return nil
}

type organizationHTTPSourceResolver struct{}

func (organizationHTTPSourceResolver) ResolveSource(
	_ context.Context,
	_ string,
	ref productivity.ResourceRef,
) (productivity.ResolvedSource, error) {
	if ref.ID == "archived" {
		return productivity.ResolvedSource{Available: true, Archived: true, Title: "Archived"}, nil
	}

	if ref.ID == "missing" {
		return productivity.ResolvedSource{Available: false}, nil
	}

	amount := int64(12345)
	occurredAt := time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC)

	return productivity.ResolvedSource{
		Available: true, Title: "Current business title", Amount: &amount, Date: &occurredAt,
	}, nil
}

func TestOrganizationHTTPProjectsFinancialSourceFieldsAsIntegerCents(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	ref := productivity.ResourceRef{Domain: "purchases", ID: "financial"}
	repo.lists["system:achats"] = productivity.OrganizationList{
		ID: "system:achats", OwnerID: "development@local", Name: "Achats",
		Domain: "purchases", Visibility: productivity.VisibilityPrivate, Version: 1,
	}
	repo.items["purchase"] = productivity.Item{
		ID: "purchase", OwnerID: "development@local", ListID: "system:achats",
		Type: "purchase", Title: "Achat", Resource: &ref, Version: 1,
	}

	response, err := server.Client().Get(server.URL + "/api/v1/items?listId=system:achats")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("list financial projection status = %d", response.StatusCode)
	}

	var items []organizationItemBody
	if err := json.NewDecoder(response.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 {
		t.Fatalf("financial item count = %d, want one", len(items))
	}

	amount := items[0].Fields["system:achats:amountCents"]
	if amount.Amount == nil || *amount.Amount != 12345 || amount.Type != productivity.FieldAmount {
		t.Fatalf("REST amount is not exposed as integer cents: %+v", amount)
	}

	date := items[0].Fields["system:achats:occurredAt"]
	if date.Date == nil || !date.Date.Equal(time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC)) ||
		date.Type != productivity.FieldDate {
		t.Fatalf("REST financial date is not projected: %+v", date)
	}
}

func (r *organizationHTTPRepo) CreateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
	r.lists[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) GetOrganizationList(
	_ context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	v, ok := r.lists[id]
	if !ok || v.OwnerID != owner {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationHTTPRepo) ListOrganizationLists(
	_ context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	out := []productivity.OrganizationList{}

	for _, v := range r.lists {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) UpdateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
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

func (r *organizationHTTPRepo) CreateItem(_ context.Context, v productivity.Item) error {
	if v.IdempotencyKey != "" {
		for _, existing := range r.items {
			if existing.OwnerID == v.OwnerID && existing.ListID == v.ListID &&
				existing.IdempotencyKey == v.IdempotencyKey {
				return domain.ErrConflict
			}
		}
	}

	r.items[v.ID] = v
	if r.createItemConflictAfterInsert {
		r.createItemConflictAfterInsert = false

		return domain.ErrConflict
	}

	return nil
}

func (*organizationHTTPRepo) NextItemPublicID(context.Context, string) (string, error) {
	return "HS-1", nil
}

func (r *organizationHTTPRepo) GetItem(_ context.Context, owner, id string) (productivity.Item, error) {
	v, ok := r.items[id]
	if !ok || v.OwnerID != owner {
		return productivity.Item{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationHTTPRepo) GetItemByIdempotencyKey(
	_ context.Context,
	owner, listID, key string,
) (productivity.Item, error) {
	if r.hideIdempotencyLookupOnce {
		r.hideIdempotencyLookupOnce = false

		return productivity.Item{}, domain.ErrNotFound
	}

	for _, item := range r.items {
		if item.OwnerID == owner && item.ListID == listID && item.IdempotencyKey == key {
			return item, nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (r *organizationHTTPRepo) GetItemByPublicID(
	_ context.Context,
	owner, publicID string,
) (productivity.Item, error) {
	for _, v := range r.items {
		if v.OwnerID == owner && v.PublicID == publicID {
			return v, nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (r *organizationHTTPRepo) GetItemsByIDs(
	_ context.Context,
	owner string,
	ids []string,
) ([]productivity.Item, error) {
	items := make([]productivity.Item, 0, len(ids))
	for _, id := range ids {
		item, ok := r.items[id]
		if !ok || item.OwnerID != owner {
			continue
		}

		items = append(items, item)
	}

	return items, nil
}

func (r *organizationHTTPRepo) ListItems(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	out := []productivity.Item{}

	for _, v := range r.items {
		if v.OwnerID == owner && v.ListID == listID {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) SearchRelationChoiceItems(
	_ context.Context,
	owner, query string,
	limit int,
) ([]productivity.Item, error) {
	out := make([]productivity.Item, 0, limit)

	for _, item := range r.items {
		if item.OwnerID == owner && !item.IsArchived() && item.Type != "resource" &&
			(strings.Contains(strings.ToLower(item.Title), query) ||
				strings.Contains(strings.ToLower(item.PublicID), query)) {
			out = append(out, item)
			if len(out) == limit {
				break
			}
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) UpdateItem(_ context.Context, v productivity.Item) error {
	current, ok := r.items[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.items[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) BulkUpdateItems(_ context.Context, items []productivity.Item) error {
	for _, item := range items {
		current, ok := r.items[item.ID]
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
		r.items[item.ID] = item
	}

	return nil
}

func (r *organizationHTTPRepo) CreateFieldDefinition(_ context.Context, v productivity.FieldDefinition) error {
	r.fields[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) GetFieldDefinition(
	_ context.Context,
	owner, id string,
) (productivity.FieldDefinition, error) {
	v, ok := r.fields[id]
	if !ok || v.OwnerID != owner {
		return productivity.FieldDefinition{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationHTTPRepo) ListFieldDefinitions(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	out := []productivity.FieldDefinition{}

	for _, v := range r.fields {
		if v.OwnerID == owner && v.ListID == listID {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) UpdateFieldDefinition(_ context.Context, v productivity.FieldDefinition) error {
	current, ok := r.fields[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.fields[v.ID] = v

	return nil
}

func organizationHTTPServer(t *testing.T) (*httptest.Server, *organizationHTTPRepo) {
	t.Helper()

	cfg := config.Config{Environment: "development"}
	handler, repo := organizationHTTPHandler(t)

	return httptest.NewServer(NewRouter(cfg, zap.NewNop(), auth.NewManager(handler.settings), handler)), repo
}

func organizationHTTPHandler(t *testing.T) (*Handler, *organizationHTTPRepo) {
	t.Helper()

	cfg := config.Config{Environment: "development"}
	state := settings.RuntimeSettings{
		AuthDisabled:  true,
		SessionSecret: "a secret long enough for secure session cookies",
		Version:       1,
		UpdatedAt:     time.Now().UTC(),
	}

	runtime := settings.NewController(
		settings.NewService(&runtimeRepository{value: state}, fixedClock{}),
		auth.NewBuilder(cfg),
		zap.NewNop(),
		cfg.Environment,
	)
	if err := runtime.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	repo := &organizationHTTPRepo{
		lists:    map[string]productivity.OrganizationList{},
		items:    map[string]productivity.Item{},
		fields:   map[string]productivity.FieldDefinition{},
		spaces:   map[string]productivity.Space{},
		folders:  map[string]productivity.Folder{},
		comments: map[string]productivity.ItemComment{},
	}
	handler := &Handler{
		settings: runtime,
		organization: productivity.NewOrganizationService(
			repo, fixedClock{}, organizationHTTPSourceResolver{},
		),
	}
	handler.itemCompletion = itemcompletion.New(handler.organization, nil, fixedClock{})

	return handler, repo
}

func TestOrganizationHTTPBulkUpdateAppliesOnePatchToVersionedSelection(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()

	listResponse, err := client.Post(
		server.URL+"/api/v1/lists",
		"application/json",
		strings.NewReader(`{"name":"Liste bulk","domain":"maintenance","visibility":"private"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	var list struct {
		ID string `json:"id"`
	}
	if listResponse.StatusCode != http.StatusOK || json.NewDecoder(listResponse.Body).Decode(&list) != nil {
		body, _ := io.ReadAll(listResponse.Body)
		_ = listResponse.Body.Close()
		t.Fatalf("create list status=%d body=%s", listResponse.StatusCode, body)
	}

	_ = listResponse.Body.Close()

	itemIDs := make([]string, 0, 2)

	for _, title := range []string{"First", "Second"} {
		response, createErr := client.Post(
			server.URL+"/api/v1/items?listId="+list.ID,
			"application/json",
			strings.NewReader(`{"type":"task","title":"`+title+`"}`),
		)
		if createErr != nil {
			t.Fatal(createErr)
		}

		var item struct {
			ID      string `json:"id"`
			Version uint64 `json:"version"`
		}
		if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&item) != nil {
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			t.Fatalf("create item status=%d body=%s", response.StatusCode, body)
		}

		_ = response.Body.Close()

		if item.Version != 1 {
			t.Fatalf("created item version = %d, want 1", item.Version)
		}

		itemIDs = append(itemIDs, item.ID)
	}

	requestBody := `{"listId":"` + list.ID + `","items":[{"id":"` + itemIDs[0] + `","version":1},{"id":"` + itemIDs[1] + `","version":1}],"changes":{"type":"bug"}}`

	response, err := client.Post(
		server.URL+"/api/v1/items/bulk-update",
		"application/json",
		strings.NewReader(requestBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("bulk update status=%d body=%s", response.StatusCode, body)
	}

	var result struct {
		Items []struct {
			ID      string `json:"id"`
			Version uint64 `json:"version"`
		} `json:"items"`
	}
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if len(result.Items) != 2 {
		t.Fatalf("bulk response items = %#v", result.Items)
	}

	for _, id := range itemIDs {
		item := repo.items[id]
		if item.Type != "bug" || item.Version != 2 || item.Title == "" {
			t.Fatalf("bulk update did not preserve item data: %+v", item)
		}
	}
}

//nolint:gocognit // Keep the REST lifecycle and resolved-read regression in one end-to-end scenario.
func TestOrganizationHTTPCRUDArchiveRestoreAndIsolation(t *testing.T) {
	server, _ := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()

	response, err := client.Post(
		server.URL+"/api/v1/lists",
		"application/json",
		strings.NewReader(
			`{"name":"Achats","description":"","domain":"purchases","icon":"","color":"","visibility":"private","sharedWith":[],"commands":[{"id":"open","label":"Ouvrir","kind":"open-list"}]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("create list status=%d body=%s", response.StatusCode, body)
	}

	var listBody struct {
		ID       string                     `json:"id"`
		Version  uint64                     `json:"version"`
		Commands []productivity.ListCommand `json:"commands"`
	}
	if err := json.NewDecoder(response.Body).Decode(&listBody); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if listBody.ID == "" || listBody.Version != 1 {
		t.Fatalf("liste inattendue: %+v", listBody)
	}

	if len(listBody.Commands) != 1 || listBody.Commands[0].Kind != "open-list" {
		t.Fatalf("commands were not persisted/read through REST: %+v", listBody.Commands)
	}

	update, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/lists/"+listBody.ID,
		strings.NewReader(
			`{"name":"Achats","description":"","domain":"purchases","icon":"","color":"","visibility":"private","sharedWith":[],"commands":[{"id":"open","label":"Ouvrir la liste","kind":"open-list","shortcut":"alt+n"}],"version":1}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	update.Header.Set("Content-Type", "application/json")

	response, err = client.Do(update)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("update commands status=%d body=%s", response.StatusCode, body)
	}

	if err := json.NewDecoder(response.Body).Decode(&listBody); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if listBody.Version != 2 || listBody.Commands[0].Shortcut != "alt+n" {
		t.Fatalf("command/version after REST update: %+v", listBody)
	}

	response, err = client.Get(server.URL + "/api/v1/lists")
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("list lists status=%v", response.StatusCode)
	}

	listJSON, err := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if err != nil {
		t.Fatal(err)
	}

	var rawLists []map[string]json.RawMessage
	if err := json.Unmarshal(listJSON, &rawLists); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"id", "name", "ownerId", "version"} {
		if _, ok := rawLists[0][key]; !ok {
			t.Errorf("GET /lists JSON lacks camelCase key %q: %s", key, listJSON)
		}
	}

	for _, key := range []string{"ID", "Name", "OwnerID", "Version"} {
		if _, ok := rawLists[0][key]; ok {
			t.Errorf("GET /lists JSON unexpectedly has Go key %q: %s", key, listJSON)
		}
	}

	response, err = client.Post(
		server.URL+"/api/v1/items?listId="+listBody.ID,
		"application/json",
		strings.NewReader(
			`{"type":"task","title":"Choisir","description":"","status":"todo","order":1,"dueAt":null,"completedAt":null,"owner":"","sourceRef":{"domain":"purchases","id":"purchase-1"},"fields":{"budget":{"type":"amount","amount":125000}}}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("create item status=%d body=%s", response.StatusCode, body)
	}

	itemJSON, err := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if err != nil {
		t.Fatal(err)
	}

	var rawItem map[string]json.RawMessage
	if err := json.Unmarshal(itemJSON, &rawItem); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"id", "publicId", "listId", "ownerId", "sourceRef", "fields", "version"} {
		if _, ok := rawItem[key]; !ok {
			t.Errorf("POST /items JSON lacks camelCase key %q: %s", key, itemJSON)
		}
	}

	if got := string(rawItem["publicId"]); got != `"HS-1"` {
		t.Fatalf("POST /items publicId = %s, want \"HS-1\"", got)
	}

	for _, key := range []string{"ID", "ListID", "OwnerID", "Resource", "Source", "Fields", "Version"} {
		if _, ok := rawItem[key]; ok {
			t.Errorf("POST /items JSON unexpectedly has Go key %q: %s", key, itemJSON)
		}
	}

	var item organizationItemBody
	if err := json.Unmarshal(itemJSON, &item); err != nil {
		t.Fatal(err)
	}

	if item.Resource == nil || item.Resource.ID != "purchase-1" {
		t.Fatalf("REST did not expose stable sourceRef: %+v", item)
	}

	response, err = client.Post(
		server.URL+"/api/v1/items?listId="+listBody.ID,
		"application/json",
		strings.NewReader(`{"type":"task","title":"Sub-item"}`),
	)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("create child status=%v err=%v", response.StatusCode, err)
	}

	var child organizationItemBody
	if err = json.NewDecoder(response.Body).Decode(&child); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
	parentPayload, _ := json.Marshal(map[string]any{"parentId": item.ID, "version": child.Version})

	parentRequest, requestErr := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/items/"+child.ID+"/parent",
		bytes.NewReader(parentPayload),
	)
	if requestErr != nil {
		t.Fatal(requestErr)
	}

	parentRequest.Header.Set("Content-Type", "application/json")

	response, err = client.Do(parentRequest)
	if err != nil || response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("attach parent status=%v err=%v body=%s", response.StatusCode, err, body)
	}

	if err = json.NewDecoder(response.Body).Decode(&child); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if child.ParentID != item.ID || child.ParentType != "task" || child.Depth != 1 {
		t.Fatalf("hierarchy projection missing from REST response: %+v", child)
	}

	response, err = client.Get(server.URL + "/api/v1/items?listId=" + listBody.ID)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("list items source read-model status=%v", response.StatusCode)
	}

	resolvedJSON, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	var rawResolvedItems []map[string]json.RawMessage
	if err := json.Unmarshal(resolvedJSON, &rawResolvedItems); err != nil {
		t.Fatal(err)
	}

	var rawTarget map[string]json.RawMessage

	for _, rawItem := range rawResolvedItems {
		var id string
		if err := json.Unmarshal(rawItem["id"], &id); err != nil {
			t.Fatal(err)
		}

		if id == item.ID {
			rawTarget = rawItem

			break
		}
	}

	for _, key := range []string{"id", "listId", "ownerId", "sourceRef", "source", "fields", "version"} {
		if _, ok := rawTarget[key]; !ok {
			t.Errorf("GET /items JSON lacks camelCase key %q on source item: %s", key, resolvedJSON)
		}
	}

	for _, key := range []string{"ID", "ListID", "OwnerID", "Resource", "Source", "Fields", "Version"} {
		if _, ok := rawTarget[key]; ok {
			t.Errorf("GET /items JSON unexpectedly has Go key %q: %s", key, resolvedJSON)
		}
	}

	var resolvedItems []organizationItemBody
	if err = json.Unmarshal(resolvedJSON, &resolvedItems); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	var resolvedTarget *organizationItemBody

	for i := range resolvedItems {
		if resolvedItems[i].ID == item.ID {
			resolvedTarget = &resolvedItems[i]

			break
		}
	}

	if resolvedTarget == nil || resolvedTarget.Source == nil ||
		!resolvedTarget.Source.Available || resolvedTarget.Source.Title != "Current business title" {
		t.Fatalf("HTTP source resolution missing or stale: %+v", resolvedItems)
	}

	for _, sourceID := range []string{"archived", "missing"} {
		sourcePayload := `{"type":"task","title":"` + sourceID + `","description":"","status":"todo","order":2,"dueAt":null,"completedAt":null,"owner":"","sourceRef":{"domain":"purchases","id":"` + sourceID + `"},"fields":{}}`

		response, err = client.Post(
			server.URL+"/api/v1/items?listId="+listBody.ID,
			"application/json", strings.NewReader(sourcePayload),
		)
		if err != nil || response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("create %s source item status=%v body=%s", sourceID, response.StatusCode, body)
		}

		_ = response.Body.Close()
	}

	response, err = client.Get(server.URL + "/api/v1/items?listId=" + listBody.ID)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("list source states status=%v", response.StatusCode)
	}

	resolvedItems = nil
	if err = json.NewDecoder(response.Body).Decode(&resolvedItems); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if len(resolvedItems) != 4 {
		t.Fatalf("resolved source item count = %d, want 4", len(resolvedItems))
	}

	states := map[string]productivity.ResolvedSource{}

	for _, readItem := range resolvedItems {
		if readItem.Source != nil {
			states[readItem.Resource.ID] = *readItem.Source
		}
	}

	if !states["archived"].Available || !states["archived"].Archived || states["missing"].Available {
		t.Fatalf("source availability/archive states are wrong: %+v", states)
	}

	request, _ := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/items/"+item.ID,
		strings.NewReader(
			`{"listId":"`+listBody.ID+`","type":"task","title":"Choisi","description":"","status":"todo","order":1,"dueAt":null,"completedAt":null,"owner":"","sourceRef":{"domain":"purchases","id":"purchase-1"},"fields":{},"version":1}`,
		),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("update item status=%d", response.StatusCode)
	}

	_ = response.Body.Close()

	response, err = client.Get(server.URL + "/api/v1/items?listId=" + listBody.ID)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("list items status=%v", response.StatusCode)
	}

	var readItems []organizationItemBody
	if err := json.NewDecoder(response.Body).Decode(&readItems); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	purchaseItemResolved := false

	for _, readItem := range readItems {
		if readItem.Resource != nil && readItem.Resource.ID == "purchase-1" &&
			readItem.Source != nil && readItem.Source.Available &&
			readItem.Source.Title == "Current business title" {
			purchaseItemResolved = true
		}
	}

	if !purchaseItemResolved {
		t.Fatalf("REST read did not resolve business source: %+v", readItems)
	}

	request, _ = http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/items/"+item.ID+"/archive",
		strings.NewReader(`{"version":1}`),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale archive status=%d", response.StatusCode)
	}

	_ = response.Body.Close()

	response, err = client.Get(server.URL + "/api/v1/items/" + item.ID)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("owner read status=%d", response.StatusCode)
	}

	_ = response.Body.Close()
}

// The web client adds an item with only its type and title; every other field
// must stay optional on creation or the quick-add form is rejected with a 422.
func TestOrganizationHTTPCreatesAFieldFromTheMinimalPayloadOfTheViewsDialog(t *testing.T) {
	server, _ := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()
	post := func(path, body string) (int, []byte) {
		response, err := client.Post(server.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)

		return response.StatusCode, raw
	}

	status, raw := post(
		"/api/v1/lists",
		`{"name":"Travaux","description":"","domain":"maintenance","icon":"","color":"","visibility":"private","sharedWith":[]}`,
	)
	if status != http.StatusOK {
		t.Fatalf("create list status=%d body=%s", status, raw)
	}

	var list struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}

	status, raw = post("/api/v1/fields?listId="+list.ID, `{"name":"Budget","type":"amount","order":1}`)
	if status != http.StatusOK && status != http.StatusCreated {
		t.Fatalf("create field status=%d body=%s", status, raw)
	}

	if !strings.Contains(string(raw), `"name":"Budget"`) {
		t.Fatalf("unexpected field: %s", raw)
	}

	response, err := client.Get(server.URL + "/api/v1/fields?listId=" + list.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var fields []struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Type       string   `json:"type"`
		Provenance string   `json:"provenance"`
		Options    []string `json:"options"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&fields) != nil {
		t.Fatalf("list fields status=%d", response.StatusCode)
	}

	foundPriority := false

	for _, field := range fields {
		if field.ID != "standard:priority:"+list.ID {
			continue
		}

		foundPriority = field.Name == "Priority" && field.Type == "select" &&
			field.Provenance == "standard:priority" &&
			strings.Join(field.Options, ",") == "Urgent,High,Normal,Low"
	}

	if !foundPriority {
		t.Fatalf("standard priority field missing from API: %+v", fields)
	}
}

func TestOrganizationHTTPCreatesItemFromTheMinimalQuickAddPayload(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()
	post := func(path, body string) (int, []byte) {
		response, err := client.Post(server.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)

		return response.StatusCode, raw
	}

	status, raw := post(
		"/api/v1/lists",
		`{"name":"Travaux","description":"","domain":"maintenance","icon":"","color":"","visibility":"private","sharedWith":[]}`,
	)
	if status != http.StatusOK {
		t.Fatalf("create list status=%d body=%s", status, raw)
	}

	var list struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}

	status, raw = post("/api/v1/items?listId="+list.ID, `{"type":"task","title":"Peindre le salon"}`)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("quick add status=%d body=%s", status, raw)
	}

	var item struct {
		Title                string `json:"title"`
		Type                 string `json:"type"`
		Status               string `json:"status"`
		ShowPullRequestBadge bool   `json:"showPullRequestBadge"`
		Version              uint64 `json:"version"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatal(err)
	}

	if item.Title != "Peindre le salon" || item.Type != "task" || item.Version != 1 ||
		!item.ShowPullRequestBadge {
		t.Fatalf("unexpected item: %s", raw)
	}

	if len(repo.items) != 1 {
		t.Fatalf("stored items = %d, want 1", len(repo.items))
	}
}

func TestOrganizationHTTPRejectsUnknownPrefixAndKeepsLegacyDefault(t *testing.T) {
	server, _ := organizationHTTPServer(t)
	defer server.Close()

	post := func(path, body string) (int, []byte) {
		response, err := server.Client().Post(server.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)

		return response.StatusCode, raw
	}
	if status, body := post(
		"/api/v1/lists",
		`{"name":"Projet","itemPrefix":"JWT"}`,
	); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown prefix: %d %s", status, body)
	}

	status, body := post("/api/v1/lists", `{"name":"Projet"}`)
	if status != http.StatusOK || !strings.Contains(string(body), `"itemPrefix":"TASK"`) {
		t.Fatalf("default list prefix: %d %s", status, body)
	}

	var list struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}

	if status, body = post("/api/v1/items?listId="+list.ID,
		`{"type":"task","title":"Test","itemPrefix":"JWT"}`); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown item prefix: %d %s", status, body)
	}

	if status, body = post("/api/v1/items?listId="+list.ID,
		`{"type":"task","title":"Test"}`); status != http.StatusOK && status != http.StatusCreated {
		t.Fatalf("legacy item creation: %d %s", status, body)
	}
}

func TestOrganizationHTTPReplaysItemCreationWithIdempotencyKey(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	list := productivity.OrganizationList{
		ID: "system:entretien", OwnerID: "development@local", Domain: "maintenance", Version: 1,
	}
	repo.lists[list.ID] = list
	repo.createItemConflictAfterInsert = true

	post := func() (int, organizationItemBody) {
		t.Helper()

		response, err := server.Client().Post(
			server.URL+"/api/v1/items?listId="+list.ID,
			"application/json",
			strings.NewReader(`{"type":"Task","title":"Review the boiler","idempotencyKey":"maintenance-plan-1"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		var item organizationItemBody
		if err := json.NewDecoder(response.Body).Decode(&item); err != nil {
			t.Fatal(err)
		}

		return response.StatusCode, item
	}

	firstStatus, first := post()

	secondStatus, replay := post()
	if (firstStatus != http.StatusOK && firstStatus != http.StatusCreated) ||
		secondStatus != firstStatus || replay.ID != first.ID || len(repo.items) != 1 {
		t.Fatalf(
			"replay is not idempotent: first status=%d, second status=%d, first=%+v, replay=%+v, stored=%d",
			firstStatus,
			secondStatus,
			first,
			replay,
			len(repo.items),
		)
	}
}

func TestOrganizationHTTPRejectsIdempotencyKeyCollision(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	list := productivity.OrganizationList{
		ID: "system:entretien", OwnerID: "development@local", Domain: "maintenance", Version: 1,
	}
	repo.lists[list.ID] = list
	post := func(body string) int {
		t.Helper()

		response, err := server.Client().Post(
			server.URL+"/api/v1/items?listId="+list.ID,
			"application/json",
			strings.NewReader(body),
		)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		return response.StatusCode
	}

	first := `{"type":"task","title":"Buy milk","description":"entier","fields":{"price":{"type":"amount","amount":250}},"idempotencyKey":"offline-create-1"}`
	if status := post(first); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("initial creation status=%d", status)
	}

	collision := `{"type":"task","title":"Buy milk","description":"semi-skimmed","fields":{"price":{"type":"amount","amount":275}},"idempotencyKey":"offline-create-1"}`
	if status := post(collision); status != http.StatusConflict {
		t.Fatalf("key collision status=%d, want 409", status)
	}

	if len(repo.items) != 1 {
		t.Fatalf("the collision created a duplicate item: %d", len(repo.items))
	}

	for _, item := range repo.items {
		if item.Description != "entier" || item.Fields["price"].Amount == nil ||
			*item.Fields["price"].Amount != 250 {
			t.Fatalf("the collision changed the original intent: %+v", item)
		}
	}
}

func TestOrganizationHTTPRejectsConcurrentIdempotencyKeyCollision(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	list := productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Domain: "maintenance", Version: 1,
	}
	repo.lists[list.ID] = list
	originalIntent := organizationItemCreateBody{
		Type: "task", Title: "Buy milk", Description: "entier",
		IdempotencyKey: "concurrent-offline-create",
	}

	fingerprint, err := organizationItemCreateFingerprint(originalIntent)
	if err != nil {
		t.Fatal(err)
	}

	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: list.ID, OwnerID: list.OwnerID,
		Type: "task", Title: originalIntent.Title, Description: originalIntent.Description,
		Fields: map[string]productivity.CustomValue{}, ShowPullRequestBadge: true,
		IdempotencyKey:         originalIntent.IdempotencyKey,
		IdempotencyFingerprint: fingerprint,
		Version:                1,
	}
	repo.hideIdempotencyLookupOnce = true

	response, err := server.Client().Post(
		server.URL+"/api/v1/items?listId="+list.ID,
		"application/json",
		strings.NewReader(
			`{"type":"task","title":"Buy milk","description":"semi-skimmed","idempotencyKey":"concurrent-offline-create"}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusConflict {
		t.Fatalf("collision after concurrent race: status=%d, want 409", response.StatusCode)
	}

	if len(repo.items) != 1 || repo.items["item-1"].Description != "entier" {
		t.Fatalf("the concurrent collision changed the existing item: %+v", repo.items)
	}
}

func TestOrganizationItemCreateFingerprintBindsAllCreateIntentFields(t *testing.T) {
	amount := int64(250)
	changedAmount := int64(275)
	base := organizationItemCreateBody{
		Type: "task", Title: "Buy milk", Description: "entier",
		Fields: map[string]productivity.CustomValue{
			"price": {Type: "amount", Amount: &amount},
		},
	}

	fingerprint, err := organizationItemCreateFingerprint(base)
	if err != nil {
		t.Fatal(err)
	}

	repeated, err := organizationItemCreateFingerprint(base)
	if err != nil || repeated != fingerprint {
		t.Fatalf("identical create intent fingerprint=%q err=%v, want %q", repeated, err, fingerprint)
	}

	changed := []organizationItemCreateBody{
		{Type: "bug", Title: base.Title, Description: base.Description, Fields: base.Fields},
		{Type: base.Type, Title: base.Title, Description: "semi-skimmed", Fields: base.Fields},
		{Type: base.Type, Title: "Acheter du beurre", Description: base.Description, Fields: base.Fields},
		{
			Type: base.Type, Title: base.Title, Description: base.Description,
			Fields: map[string]productivity.CustomValue{
				"price": {Type: "amount", Amount: &changedAmount},
			},
		},
		{
			Type:        base.Type,
			Title:       base.Title,
			Description: base.Description,
			Fields:      base.Fields,
			Checklists: []productivity.Checklist{
				{Name: "Courses", Entries: []productivity.ChecklistEntry{{Text: "Lait"}}},
			},
		},
	}
	for index, intent := range changed {
		candidate, fingerprintErr := organizationItemCreateFingerprint(intent)
		if fingerprintErr != nil || candidate == fingerprint {
			t.Fatalf("modification %d collision fingerprint=%q err=%v", index, candidate, fingerprintErr)
		}
	}
}

func TestOrganizationHTTPOfflineReplayRejectsStaleItemVersion(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	now := time.Now().UTC()
	repo.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Domain: "maintenance", Version: 1,
	}
	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "development@local",
		Type: "task", Title: "Buy milk", Fields: map[string]productivity.CustomValue{},
		ShowPullRequestBadge: true, Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	put := func(title string) int {
		t.Helper()

		request, err := http.NewRequest(
			http.MethodPut,
			server.URL+"/api/v1/items/item-1",
			strings.NewReader(
				`{"listId":"list-1","type":"task","title":"`+title+`","description":"","status":"Not started","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},"showPullRequestBadge":true,"version":1}`,
			),
		)
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		return response.StatusCode
	}

	if status := put("Buy milk bio"); status != http.StatusOK {
		t.Fatalf("first versioned update: status=%d", status)
	}

	if status := put("Buy milk entier"); status != http.StatusConflict {
		t.Fatalf("offline replay with stale version: status=%d, want 409", status)
	}

	if got := repo.items["item-1"]; got.Title != "Buy milk bio" || got.Version != 2 {
		t.Fatalf("the conflicting update overwrote the current version: %+v", got)
	}
}

func (r *organizationHTTPRepo) CreateSpace(_ context.Context, v productivity.Space) error {
	r.spaces[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) GetSpace(_ context.Context, owner, id string) (productivity.Space, error) {
	v, ok := r.spaces[id]
	if !ok || v.OwnerID != owner {
		return productivity.Space{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationHTTPRepo) ListSpaces(
	_ context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.Space, error) {
	out := []productivity.Space{}

	for _, v := range r.spaces {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) UpdateSpace(_ context.Context, v productivity.Space) error {
	if current, ok := r.spaces[v.ID]; !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.spaces[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) CreateFolder(_ context.Context, v productivity.Folder) error {
	r.folders[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) GetFolder(_ context.Context, owner, id string) (productivity.Folder, error) {
	v, ok := r.folders[id]
	if !ok || v.OwnerID != owner {
		return productivity.Folder{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *organizationHTTPRepo) ListFolders(
	_ context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.Folder, error) {
	out := []productivity.Folder{}

	for _, v := range r.folders {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *organizationHTTPRepo) UpdateFolder(_ context.Context, v productivity.Folder) error {
	if current, ok := r.folders[v.ID]; !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.folders[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) MoveFolder(_ context.Context, v productivity.Folder) error {
	if current, ok := r.folders[v.ID]; !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.folders[v.ID] = v

	return nil
}

func (r *organizationHTTPRepo) ReorderSpaces(
	_ context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	for _, target := range targets {
		current, ok := r.spaces[target.ID]
		if !ok || current.OwnerID != owner || current.Version != target.Version {
			return domain.ErrConflict
		}
	}

	for _, target := range targets {
		current := r.spaces[target.ID]
		current.Order, current.Version = target.Order, target.Version+1
		r.spaces[target.ID] = current
	}

	return nil
}

func (r *organizationHTTPRepo) ReorderFolders(
	_ context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	for _, target := range targets {
		current, ok := r.folders[target.ID]
		if !ok || current.OwnerID != owner || current.Version != target.Version {
			return domain.ErrConflict
		}
	}

	for _, target := range targets {
		current := r.folders[target.ID]
		current.Order, current.Version = target.Order, target.Version+1
		r.folders[target.ID] = current
	}

	return nil
}

func (r *organizationHTTPRepo) ReorderLists(
	_ context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	for _, target := range targets {
		current, ok := r.lists[target.ID]
		if !ok || current.OwnerID != owner || current.Version != target.Version {
			return domain.ErrConflict
		}
	}

	for _, target := range targets {
		current := r.lists[target.ID]
		current.Order, current.Version = target.Order, target.Version+1
		r.lists[target.ID] = current
	}

	return nil
}

//nolint:gocognit // One end-to-end scenario keeps the hierarchy lifecycle readable.
func TestOrganizationHTTPHierarchyLifecycle(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()
	call := func(method, path, body string, into any) int {
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)
		if into != nil && response.StatusCode < http.StatusBadRequest {
			if err = json.Unmarshal(raw, into); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, raw)
			}
		}

		if response.StatusCode >= http.StatusBadRequest {
			t.Logf("%s %s -> %d %s", method, path, response.StatusCode, raw)
		}

		return response.StatusCode
	}

	var home, work spaceBody
	if got := call(
		http.MethodPost,
		"/api/v1/spaces",
		`{"name":"Maison","icon":"home","itemOpenMode":"fullscreen"}`,
		&home,
	); got != http.StatusOK {
		t.Fatalf("create space = %d", got)
	}

	if got := call(
		http.MethodPost,
		"/api/v1/spaces",
		`{"name":"Dev Hello asso","color":"#336699","order":2}`,
		&work,
	); got != http.StatusOK {
		t.Fatalf("create second space = %d", got)
	}

	if home.Version != 1 || home.OwnerID != "development@local" ||
		home.ItemOpenMode != productivity.ItemOpenFullscreen || work.Color != "#336699" || work.Order != 2 {
		t.Fatalf("unexpected spaces: %+v %+v", home, work)
	}

	if got := call(http.MethodPost, "/api/v1/spaces", `{"name":"  "}`, nil); got != http.StatusUnprocessableEntity {
		t.Fatalf("blank space name = %d, want 422", got)
	}

	// Readable address segments: optional, unique per level, kept when an update omits them.
	var addressed spaceBody
	if got := call(
		http.MethodPost,
		"/api/v1/spaces",
		`{"name":"Projets","slug":"Projets"}`,
		&addressed,
	); got != http.StatusOK ||
		addressed.Slug != "projets" {
		t.Fatalf("create space with slug = %d %+v", got, addressed)
	}

	if got := call(
		http.MethodPost,
		"/api/v1/spaces",
		`{"name":"Bis","slug":"projets"}`,
		nil,
	); got != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate space slug = %d, want 422", got)
	}

	if got := call(
		http.MethodPut, "/api/v1/spaces/"+addressed.ID,
		`{"name":"Projets perso","description":"","icon":"","color":"","order":0,"version":1}`, &addressed,
	); got != http.StatusOK || addressed.Slug != "projets" {
		t.Fatalf("update without slug = %d %+v, want slug kept", got, addressed)
	}

	if got := call(
		http.MethodPut, "/api/v1/spaces/"+addressed.ID,
		`{"name":"Projets perso","description":"","icon":"","color":"","order":0,"slug":"","version":2}`, &addressed,
	); got != http.StatusOK || addressed.Slug != "" {
		t.Fatalf("update with empty slug = %d %+v, want slug cleared", got, addressed)
	}

	if got := call(
		http.MethodPost, "/api/v1/spaces/"+addressed.ID+"/archive", `{"version":3}`, nil,
	); got != http.StatusOK {
		t.Fatalf("archive addressed space = %d", got)
	}

	var folder folderBody
	if got := call(
		http.MethodPost,
		"/api/v1/folders",
		`{"spaceId":"`+home.ID+`","name":"Achats et devis"}`,
		&folder,
	); got != http.StatusOK {
		t.Fatalf("create folder = %d", got)
	}

	var list organizationListBody
	if got := call(
		http.MethodPost,
		"/api/v1/lists",
		`{"name":"Courses","folderId":"`+folder.ID+`","itemOpenMode":"modal"}`,
		&list,
	); got != http.StatusOK {
		t.Fatalf("create list from a folder = %d", got)
	}

	if list.SpaceID != home.ID || list.FolderID != folder.ID || list.Domain != "follow_up_list" ||
		list.ItemOpenMode != productivity.ItemOpenModal {
		t.Fatalf("list not placed: %+v", list)
	}

	var moved organizationListBody
	if got := call(http.MethodPost, "/api/v1/lists/"+list.ID+"/move",
		`{"spaceId":"`+work.ID+`","order":3,"version":1}`, &moved); got != http.StatusOK {
		t.Fatalf("move list = %d", got)
	}

	if moved.SpaceID != work.ID || moved.FolderID != "" || moved.Order != 3 || moved.Version != 2 {
		t.Fatalf("list not moved: %+v", moved)
	}

	// A plain edit keeps the new place.
	var renamed organizationListBody
	if got := call(
		http.MethodPut,
		"/api/v1/lists/"+list.ID,
		`{"name":"Backlog","description":"","domain":"follow_up_list","icon":"","color":"","visibility":"private","sharedWith":[],"version":2}`,
		&renamed,
	); got != http.StatusOK {
		t.Fatalf("update list = %d", got)
	}

	if renamed.Name != "Backlog" || renamed.SpaceID != work.ID || renamed.Order != 3 ||
		renamed.ItemOpenMode != productivity.ItemOpenModal {
		t.Fatalf("edit lost the place: %+v", renamed)
	}

	var descendant organizationListBody
	if got := call(
		http.MethodPost,
		"/api/v1/lists",
		`{"name":"Preserved list","folderId":"`+folder.ID+`"}`,
		&descendant,
	); got != http.StatusOK {
		t.Fatalf("create descendant list = %d", got)
	}

	// Archiving containers is logical: active children keep their own state.
	if got := call(
		http.MethodPost,
		"/api/v1/folders/"+folder.ID+"/archive",
		`{"version":1}`,
		&folder,
	); got != http.StatusOK ||
		folder.ArchivedAt == nil {
		t.Fatalf("archive non-empty folder = %d %+v", got, folder)
	}

	if got := call(
		http.MethodPost,
		"/api/v1/spaces/"+home.ID+"/archive",
		`{"version":1}`,
		&home,
	); got != http.StatusOK ||
		home.ArchivedAt == nil {
		t.Fatalf("archive non-empty space = %d %+v", got, home)
	}

	var activeLists []organizationListBody
	if got := call(http.MethodGet, "/api/v1/lists?archived=false", "", &activeLists); got != http.StatusOK ||
		len(activeLists) != 2 || activeLists[0].ArchivedAt != nil || activeLists[1].ArchivedAt != nil {
		t.Fatalf("active lists disappeared after parent archive = %d %+v", got, activeLists)
	}

	// An archive with a stale version still conflicts, independently of content.
	if got := call(
		http.MethodPost,
		"/api/v1/folders/"+folder.ID+"/archive",
		`{"version":9}`,
		nil,
	); got != http.StatusConflict {
		t.Fatalf("stale archive = %d, want 409", got)
	}

	if got := call(
		http.MethodPost,
		"/api/v1/spaces/"+home.ID+"/restore",
		`{"version":2}`,
		&home,
	); got != http.StatusOK ||
		home.ArchivedAt != nil {
		t.Fatalf("restore space = %d %+v", got, home)
	}

	if got := call(
		http.MethodPost,
		"/api/v1/folders/"+folder.ID+"/restore",
		`{"version":2}`,
		&folder,
	); got != http.StatusOK ||
		folder.ArchivedAt != nil {
		t.Fatalf("restore folder = %d %+v", got, folder)
	}

	var active []spaceBody
	if got := call(http.MethodGet, "/api/v1/spaces?archived=false", "", &active); got != http.StatusOK ||
		len(active) != 2 {
		t.Fatalf("active spaces = %d %+v", got, active)
	}

	var spaceEdit spaceBody
	if got := call(http.MethodPut, "/api/v1/spaces/"+work.ID,
		`{"name":"Dev Hello asso","description":"Projet","icon":"target","color":"blue","order":1,"version":1}`,
		&spaceEdit); got != http.StatusOK || spaceEdit.Version != 2 || spaceEdit.Description != "Projet" {
		t.Fatalf("update space = %d %+v", got, spaceEdit)
	}

	// Maison, Dev Hello asso and the archived "Projets" space of the slug checks.
	if len(repo.spaces) != 3 || len(repo.folders) != 1 {
		t.Fatalf("stored spaces=%d folders=%d", len(repo.spaces), len(repo.folders))
	}
}

func TestOrganizationHTTPReordersHierarchyInOneVersionedBatch(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()
	call := func(method, path, body string, into any) int {
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		if into != nil && response.StatusCode < http.StatusBadRequest {
			if err = json.NewDecoder(response.Body).Decode(into); err != nil {
				t.Fatal(err)
			}
		}

		return response.StatusCode
	}

	var home, dev spaceBody
	for _, creation := range []struct {
		name string
		into *spaceBody
	}{
		{name: "Maison", into: &home},
		{name: "Dev", into: &dev},
	} {
		body, err := json.Marshal(map[string]string{"name": creation.name})
		if err != nil {
			t.Fatal(err)
		}

		if status := call(http.MethodPost, "/api/v1/spaces", string(body), creation.into); status != http.StatusOK {
			t.Fatalf("create space %q = %d", creation.name, status)
		}
	}

	var result []hierarchyOrderTargetBody

	body := `{"kind":"space","targets":[{"id":"` + dev.ID + `","version":1,"order":1},{"id":"` +
		home.ID + `","version":1,"order":2}]}`
	if status := call(http.MethodPost, "/api/v1/hierarchy/reorder", body, &result); status != http.StatusOK {
		t.Fatalf("reorder spaces = %d", status)
	}

	if len(result) != 2 || result[0].ID != dev.ID || result[0].Order != 1 || result[0].Version != 2 ||
		result[1].ID != home.ID || result[1].Order != 2 || result[1].Version != 2 {
		t.Fatalf("unexpected reorder result: %+v", result)
	}

	if repo.spaces[dev.ID].Order != 1 || repo.spaces[home.ID].Order != 2 {
		t.Fatalf("stored space order not updated atomically: %+v %+v", repo.spaces[dev.ID], repo.spaces[home.ID])
	}

	if status := call(http.MethodPost, "/api/v1/hierarchy/reorder", body, nil); status != http.StatusConflict {
		t.Fatalf("replay with stale versions = %d, want 409", status)
	}
}

func TestOrganizationHTTPStatusesDefaultsEditingAndItemRank(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	client := server.Client()
	call := func(method, path, body string, into any) int {
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)
		if into != nil && response.StatusCode < http.StatusBadRequest {
			if err = json.Unmarshal(raw, into); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, raw)
			}
		}

		return response.StatusCode
	}

	var list organizationListBody
	if got := call(http.MethodPost, "/api/v1/lists", `{"name":"Travaux"}`, &list); got != http.StatusOK {
		t.Fatalf("create list = %d", got)
	}

	if len(list.Statuses) != 3 || list.Statuses[0].Name != "Not started" ||
		list.Statuses[2].Name != "Closed" || list.Statuses[2].Group != productivity.StatusClosed {
		t.Fatalf("a list without its own statuses must expose the default statuses: %+v", list.Statuses)
	}

	var first, second struct {
		ID     string `json:"id"`
		Order  int    `json:"order"`
		Status string `json:"status"`
	}

	call(
		http.MethodPost,
		"/api/v1/items?listId="+list.ID,
		`{"type":"task","title":"Peindre","status":"In progress"}`,
		&first,
	)
	call(http.MethodPost, "/api/v1/items?listId="+list.ID, `{"type":"task","title":"Poser"}`, &second)

	if first.Order == 0 || second.Order <= first.Order {
		t.Fatalf("rank must increase on creation: %d then %d", first.Order, second.Order)
	}

	var edited organizationListBody
	if got := call(
		http.MethodPut,
		"/api/v1/lists/"+list.ID,
		`{"name":"Travaux","description":"","domain":"follow_up_list","icon":"","color":"","visibility":"private","sharedWith":[],`+
			`"statuses":[{"id":"`+list.Statuses[0].ID+`","name":"Idea","color":"gray","group":"active"},`+
			`{"id":"`+list.Statuses[1].ID+`","name":"In progress","color":"blue","group":"active"},{"name":"Delivered","group":"done"}],"version":1}`,
		&edited,
	); got != http.StatusOK {
		t.Fatalf("update statuses = %d", got)
	}

	if len(edited.Statuses) != 3 || edited.Statuses[2].ID == "" || edited.Statuses[1].Name != "In progress" {
		t.Fatalf("unexpected updated statuses: %+v", edited.Statuses)
	}

	renamed := false

	for _, item := range repo.items {
		if item.ListID == list.ID && item.Title == "Peindre" {
			renamed = item.Status == "In progress"
		}
	}

	if !renamed {
		t.Fatal("the item’s status must follow the renamed status")
	}

	if got := call(
		http.MethodPut,
		"/api/v1/lists/"+list.ID,
		`{"name":"Travaux","description":"","domain":"follow_up_list","icon":"","color":"","visibility":"private","sharedWith":[],`+
			`"statuses":[{"name":"Doublon","group":"active"},{"name":"doublon","group":"active"}],"version":2}`,
		nil,
	); got != http.StatusUnprocessableEntity {
		t.Fatalf("doublon de statut = %d, want 422", got)
	}
}

func TestOrganizationHTTPChecklistsAreKeptAndExposeProgress(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	now := time.Now().UTC()
	repo.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Domain: "follow_up_list", Version: 1,
	}
	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "development@local", Type: "task", Title: "Entretien",
		Fields: map[string]productivity.CustomValue{}, ShowPullRequestBadge: true, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}

	put := func(body string) (int, []byte) {
		request, err := http.NewRequest(http.MethodPut, server.URL+"/api/v1/items/item-1", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		raw, _ := io.ReadAll(response.Body)

		return response.StatusCode, raw
	}

	invalidStatus, invalidBody := put(
		`{"listId":"list-1","type":"task","title":"Maintenance","description":"","status":"","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},"checklists":[{"id":"same","name":"First"},{"id":"same","name":"Second"}],"version":1}`,
	)

	var invalidChecklist struct {
		Code   string            `json:"code"`
		Detail string            `json:"detail"`
		Params map[string]string `json:"params"`
	}
	if err := json.Unmarshal(invalidBody, &invalidChecklist); err != nil {
		t.Fatal(err)
	}

	if invalidStatus != http.StatusUnprocessableEntity || invalidChecklist.Code != message.ServerDetail.ID() ||
		invalidChecklist.Detail != "invalid or duplicate checklist ID" ||
		invalidChecklist.Params["detail"] != "invalid or duplicate checklist ID" {
		t.Fatalf("invalid checklist response = status %d, %#v", invalidStatus, invalidChecklist)
	}

	type result struct {
		Checklists        []productivity.Checklist        `json:"checklists"`
		ChecklistProgress *productivity.ChecklistProgress `json:"checklistProgress"`
	}

	status, raw := put(
		`{"listId":"list-1","type":"task","title":"Entretien","description":"","status":"","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},` +
			`"checklists":[{"name":"Boiler","entries":[{"text":"Drain","checked":true},{"text":"Filter"},{"text":"Seal"}]}],"version":1}`,
	)
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%s", status, raw)
	}

	var saved result
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}

	if len(saved.Checklists) != 1 || saved.Checklists[0].Entries[0].ID == "" || saved.ChecklistProgress == nil ||
		*saved.ChecklistProgress != (productivity.ChecklistProgress{Done: 1, Total: 3}) {
		t.Fatalf("checklist was not saved: %s", raw)
	}

	status, raw = put(
		`{"listId":"list-1","type":"task","title":"Entretien annuel","description":"","status":"","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},"version":2}`,
	)
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%s", status, raw)
	}

	var kept result
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatal(err)
	}

	if len(kept.Checklists) != 1 || kept.ChecklistProgress == nil || kept.ChecklistProgress.Total != 3 {
		t.Fatalf("an update without a checklist cleared them: %s", raw)
	}
}

func TestOrganizationHTTPRejectsUnknownItemStatus(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	repo.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Version: 1,
	}
	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "development@local",
		Type: "task", Title: "Work", Status: "In progress", Version: 1,
	}

	request, err := http.NewRequest(http.MethodPut, server.URL+"/api/v1/items/item-1",
		strings.NewReader(`{"listId":"list-1","type":"task","title":"Work","status":"In review","version":1}`))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("statut HTTP = %d, attendu 422", response.StatusCode)
	}

	if item := repo.items["item-1"]; item.Status != "In progress" || item.Version != 1 {
		t.Fatalf("item changed despite the refusal: %+v", item)
	}
}

func TestOrganizationHTTPSummaryListOmitsDescriptionsAndUpdateKeepsThem(t *testing.T) {
	server, repo := organizationHTTPServer(t)
	defer server.Close()

	now := time.Now().UTC()
	repo.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", Version: 1,
	}
	repo.items["item-1"] = productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "development@local", Type: "task",
		Title: "Carte", Description: "Long description", Fields: map[string]productivity.CustomValue{},
		ShowPullRequestBadge: true, Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	list := func(query string) []organizationItemBody {
		response, err := server.Client().Get(server.URL + "/api/v1/items?listId=list-1" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode != http.StatusOK {
			t.Fatalf("list items status = %d", response.StatusCode)
		}

		var items []organizationItemBody
		if err := json.NewDecoder(response.Body).Decode(&items); err != nil {
			t.Fatal(err)
		}

		return items
	}

	if items := list(""); len(items) != 1 || items[0].Description != "Long description" {
		t.Fatalf("full list must retain the description: %+v", items)
	}

	if items := list("&summary=true"); len(items) != 1 || items[0].Description != "" || items[0].Title != "Carte" {
		t.Fatalf("compact list must omit only the description: %+v", items)
	}

	put := func(body string) organizationItemBody {
		request, err := http.NewRequest(http.MethodPut, server.URL+"/api/v1/items/item-1", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(response.Body)
			t.Fatalf("update status=%d body=%s", response.StatusCode, raw)
		}

		var item organizationItemBody
		if err := json.NewDecoder(response.Body).Decode(&item); err != nil {
			t.Fatal(err)
		}

		return item
	}

	renamed := put(
		`{"listId":"list-1","type":"task","title":"Renamed","status":"","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},"version":1}`,
	)
	if renamed.Description != "Long description" || renamed.Title != "Renamed" {
		t.Fatalf("an omitted description must be preserved: %+v", renamed)
	}

	cleared := put(
		`{"listId":"list-1","type":"task","title":"Renamed","description":"","status":"","order":0,"dueAt":null,"completedAt":null,"owner":"","fields":{},"version":2}`,
	)
	if cleared.Description != "" {
		t.Fatalf("une description vide doit rester un effacement explicite: %+v", cleared)
	}
}
