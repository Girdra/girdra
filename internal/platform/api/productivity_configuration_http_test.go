package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/starter"
)

type httpConfigurationRepository struct {
	mu        sync.Mutex
	templates map[string]productivity.ItemTemplate
	taskTypes map[string]productivity.TaskType
}

func newHTTPConfigurationRepository() *httpConfigurationRepository {
	return &httpConfigurationRepository{
		templates: map[string]productivity.ItemTemplate{},
		taskTypes: map[string]productivity.TaskType{},
	}
}

func (r *httpConfigurationRepository) CreateItemTemplate(_ context.Context, v productivity.ItemTemplate) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.templates[v.ID] = v

	return nil
}

func (r *httpConfigurationRepository) GetItemTemplate(
	_ context.Context,
	owner, id string,
) (productivity.ItemTemplate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, ok := r.templates[id]
	if !ok || v.OwnerID != owner {
		return productivity.ItemTemplate{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *httpConfigurationRepository) ListItemTemplates(
	_ context.Context,
	owner, workspace string,
	archived *bool,
) ([]productivity.ItemTemplate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := []productivity.ItemTemplate{}

	for _, v := range r.templates {
		if v.OwnerID == owner && v.WorkspaceID == workspace && (archived == nil || v.IsArchived() == *archived) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *httpConfigurationRepository) UpdateItemTemplate(_ context.Context, v productivity.ItemTemplate) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	old, ok := r.templates[v.ID]
	if !ok {
		return domain.ErrNotFound
	}

	if old.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.templates[v.ID] = v

	return nil
}

func (r *httpConfigurationRepository) CreateTaskType(_ context.Context, v productivity.TaskType) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.taskTypes[v.ID] = v

	return nil
}

func (r *httpConfigurationRepository) GetTaskType(_ context.Context, owner, id string) (productivity.TaskType, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, ok := r.taskTypes[id]
	if !ok || v.OwnerID != owner {
		return productivity.TaskType{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *httpConfigurationRepository) ListTaskTypes(
	_ context.Context,
	owner, workspace string,
	archived *bool,
) ([]productivity.TaskType, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := []productivity.TaskType{}

	for _, v := range r.taskTypes {
		if v.OwnerID == owner && v.WorkspaceID == workspace && (archived == nil || v.IsArchived() == *archived) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *httpConfigurationRepository) UpdateTaskType(_ context.Context, v productivity.TaskType) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	old, ok := r.taskTypes[v.ID]
	if !ok {
		return domain.ErrNotFound
	}

	if old.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.taskTypes[v.ID] = v

	return nil
}

func (r *httpConfigurationRepository) ReplaceTaskTypeReferences(
	_ context.Context,
	source, target productivity.TaskType,
	now time.Time,
) (productivity.TaskType, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	currentSource, sourceOK := r.taskTypes[source.ID]

	currentTarget, targetOK := r.taskTypes[target.ID]
	if !sourceOK || !targetOK {
		return productivity.TaskType{}, domain.ErrNotFound
	}

	if currentSource.Version != source.Version || currentTarget.Version != target.Version {
		return productivity.TaskType{}, domain.ErrConflict
	}

	if err := currentSource.ArchiveAt(now); err != nil {
		return productivity.TaskType{}, err
	}

	currentSource.Version++

	currentSource.UpdatedAt = now
	if currentSource.DefaultForLists {
		currentSource.DefaultForLists = false
		if !currentTarget.DefaultForLists {
			currentTarget.DefaultForLists = true
			currentTarget.Version++
			currentTarget.UpdatedAt = now
			r.taskTypes[target.ID] = currentTarget
		}
	}

	r.taskTypes[source.ID] = currentSource

	return currentSource, nil
}

func (r *httpConfigurationRepository) ReplaceBaseTaskTypeReferences(
	_ context.Context,
	owner, workspaceID string,
	target productivity.TaskType,
	now time.Time,
) (productivity.TaskType, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.taskTypes[target.ID]
	if !ok || current.OwnerID != owner || current.WorkspaceID != workspaceID {
		return productivity.TaskType{}, domain.ErrNotFound
	}

	if current.Version != target.Version {
		return productivity.TaskType{}, domain.ErrConflict
	}

	for id, existing := range r.taskTypes {
		if existing.OwnerID != owner || existing.WorkspaceID != workspaceID || existing.IsArchived() {
			continue
		}

		if id == target.ID {
			continue
		}

		if existing.DefaultForLists {
			existing.DefaultForLists = false
			existing.Version++
			existing.UpdatedAt = now
			r.taskTypes[id] = existing
		}
	}

	current.DefaultForLists = true
	current.Version++
	current.UpdatedAt = now
	r.taskTypes[target.ID] = current

	return current, nil
}

func TestTaskTypeHTTPCreateUpdateArchiveRestore(t *testing.T) {
	server := testRouterWithPurchases(t, &memoryPurchases{})
	defer server.Close()

	response, err := http.Post(
		server.URL+"/api/v1/task-types",
		"application/json",
		strings.NewReader(
			`{"workspaceId":"space-1","name":"Action","active":true}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		t.Fatalf("create status %d", response.StatusCode)
	}

	raw, _ := io.ReadAll(response.Body)

	var created taskTypeResponse
	if err = json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}

	if created.ID == "" || created.Version != 1 || created.WorkspaceID != "space-1" {
		t.Fatalf("bad create response: %#v: %s", created, raw)
	}

	if created.Statuses == nil || created.Fields == nil {
		t.Fatalf("empty task type arrays must be serialized as arrays: %s", raw)
	}

	body := `{"workspaceId":"space-1","name":"Updated action","statuses":["To do"],"fields":["priority"],"active":true,"version":1}`
	request, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/task-types/"+created.ID, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status %d", response.StatusCode)
	}

	var updated taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}

	if updated.Name != "Updated action" || updated.Version != 2 {
		t.Fatalf("bad update response: %#v", updated)
	}

	request, _ = http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/"+created.ID+"/archive",
		strings.NewReader(`{"version":2}`),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("archive status %d", response.StatusCode)
	}

	var archived taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&archived); err != nil {
		t.Fatal(err)
	}

	if archived.Version != 3 || archived.ArchivedAt == nil {
		t.Fatalf("bad archive response: %#v", archived)
	}

	request, _ = http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/"+created.ID+"/restore",
		strings.NewReader(`{"version":3}`),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("restore status %d", response.StatusCode)
	}

	var restored taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&restored); err != nil {
		t.Fatal(err)
	}

	if restored.Version != 4 || restored.ArchivedAt != nil {
		t.Fatalf("bad restore response: %#v", restored)
	}
}

func TestTaskTypeHTTPReplaceAndArchive(t *testing.T) {
	server := testRouterWithPurchases(t, &memoryPurchases{})
	defer server.Close()

	create := func(name string, defaultForLists bool) taskTypeResponse {
		t.Helper()

		body := fmt.Sprintf(
			`{"workspaceId":"space-1","name":%q,"active":true,"defaultForLists":%t}`,
			name,
			defaultForLists,
		)

		response, err := http.Post(server.URL+"/api/v1/task-types", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		var value taskTypeResponse
		if err = json.NewDecoder(response.Body).Decode(&value); err != nil {
			t.Fatal(err)
		}

		return value
	}

	source := create("Bug", true)
	target := create("Task", false)

	invalidRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/"+source.ID+"/replace-and-archive",
		strings.NewReader(fmt.Sprintf(`{"targetTypeId":%q,"version":%d}`, source.ID, source.Version)),
	)
	invalidRequest.Header.Set("Content-Type", "application/json")

	invalidResponse, err := http.DefaultClient.Do(invalidRequest)
	if err != nil {
		t.Fatal(err)
	}

	_ = invalidResponse.Body.Close()
	if invalidResponse.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("self-replacement status %d, want 422", invalidResponse.StatusCode)
	}

	request, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/"+source.ID+"/replace-and-archive",
		strings.NewReader(fmt.Sprintf(`{"targetTypeId":%q,"version":%d}`, target.ID, source.Version)),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("replace-and-archive status %d: %s", response.StatusCode, raw)
	}

	var retired taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&retired); err != nil {
		t.Fatal(err)
	}

	if retired.ID != source.ID || retired.Version != source.Version+1 ||
		retired.ArchivedAt == nil || retired.DefaultForLists {
		t.Fatalf("bad retired response: %#v", retired)
	}

	staleRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/"+source.ID+"/replace-and-archive",
		strings.NewReader(fmt.Sprintf(`{"targetTypeId":%q,"version":%d}`, target.ID, source.Version)),
	)
	staleRequest.Header.Set("Content-Type", "application/json")

	staleResponse, err := http.DefaultClient.Do(staleRequest)
	if err != nil {
		t.Fatal(err)
	}

	_ = staleResponse.Body.Close()
	if staleResponse.StatusCode != http.StatusConflict {
		t.Fatalf("stale replacement status %d, want 409", staleResponse.StatusCode)
	}

	response, err = http.Get(server.URL + "/api/v1/task-types?workspaceId=space-1")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var values []taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&values); err != nil {
		t.Fatal(err)
	}

	foundTarget := false

	for _, value := range values {
		if value.ID == target.ID && (!value.DefaultForLists || value.Version != target.Version+1) {
			t.Fatalf("target did not inherit the default: %#v", value)
		}

		foundTarget = foundTarget || value.ID == target.ID
	}

	if !foundTarget {
		t.Fatal("replacement type missing from workspace list")
	}
}

func TestTaskTypeHTTPReplaceBaseTaskType(t *testing.T) {
	server := testRouterWithPurchases(t, &memoryPurchases{})
	defer server.Close()

	createRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types",
		strings.NewReader(`{"workspaceId":"space-1","name":"Bug","active":true}`),
	)
	createRequest.Header.Set("Content-Type", "application/json")

	createdResponse, err := http.DefaultClient.Do(createRequest)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = createdResponse.Body.Close() }()

	var target taskTypeResponse
	if err = json.NewDecoder(createdResponse.Body).Decode(&target); err != nil {
		t.Fatal(err)
	}

	request, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/base-task/replace",
		strings.NewReader(fmt.Sprintf(
			`{"workspaceId":"space-1","targetTypeId":%q,"version":%d}`,
			target.ID,
			target.Version,
		)),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("base type replacement status %d: %s", response.StatusCode, raw)
	}

	var mapped taskTypeResponse
	if err = json.NewDecoder(response.Body).Decode(&mapped); err != nil {
		t.Fatal(err)
	}

	if mapped.ID != target.ID || !mapped.DefaultForLists || mapped.Version != target.Version+1 {
		t.Fatalf("bad base type replacement response: %#v", mapped)
	}

	staleRequest, _ := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/task-types/base-task/replace",
		strings.NewReader(fmt.Sprintf(
			`{"workspaceId":"space-1","targetTypeId":%q,"version":%d}`,
			target.ID,
			target.Version,
		)),
	)
	staleRequest.Header.Set("Content-Type", "application/json")

	staleResponse, err := http.DefaultClient.Do(staleRequest)
	if err != nil {
		t.Fatal(err)
	}

	_ = staleResponse.Body.Close()
	if staleResponse.StatusCode != http.StatusConflict {
		t.Fatalf("stale base type replacement status %d, want 409", staleResponse.StatusCode)
	}
}

var _ productivity.ProductivityConfigurationRepository = (*httpConfigurationRepository)(nil)

type installHTTPRepository struct {
	list   productivity.OrganizationList
	fields map[string]productivity.FieldDefinition
	views  map[string]productivity.SavedView
}

func newInstallHTTPRepository() *installHTTPRepository {
	return &installHTTPRepository{
		list: productivity.OrganizationList{
			ID:         "list-1",
			OwnerID:    "development@local",
			Name:       "Liste",
			Domain:     "follow_up_list",
			SpaceID:    "space-1",
			Visibility: productivity.VisibilityPrivate,
			Version:    1,
			CreatedAt:  time.Now().UTC(),
			UpdatedAt:  time.Now().UTC(),
		},
		fields: map[string]productivity.FieldDefinition{},
		views:  map[string]productivity.SavedView{},
	}
}

func (r *installHTTPRepository) CreateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
	r.list = v

	return nil
}

func (r *installHTTPRepository) GetOrganizationList(
	_ context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	if r.list.OwnerID != owner || r.list.ID != id {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return r.list, nil
}

func (r *installHTTPRepository) ListOrganizationLists(
	_ context.Context,
	owner string,
	_ productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	if r.list.OwnerID != owner {
		return nil, nil
	}

	return []productivity.OrganizationList{r.list}, nil
}

func (r *installHTTPRepository) UpdateOrganizationList(_ context.Context, v productivity.OrganizationList) error {
	if v.Version != r.list.Version+1 {
		return domain.ErrConflict
	}

	r.list = v

	return nil
}

func (*installHTTPRepository) CreateItem(context.Context, productivity.Item) error {
	return fmt.Errorf("unexpected item creation")
}

func (*installHTTPRepository) NextItemPublicID(context.Context, string) (string, error) {
	return "HS-1", nil
}

func (*installHTTPRepository) GetItem(context.Context, string, string) (productivity.Item, error) {
	return productivity.Item{}, domain.ErrNotFound
}

func (*installHTTPRepository) GetItemsByIDs(context.Context, string, []string) ([]productivity.Item, error) {
	return []productivity.Item{}, nil
}

func (*installHTTPRepository) ListItems(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	return []productivity.Item{}, nil
}

func (*installHTTPRepository) UpdateItem(context.Context, productivity.Item) error {
	return fmt.Errorf("unexpected item update")
}

func (*installHTTPRepository) BulkUpdateItems(context.Context, []productivity.Item) error {
	return fmt.Errorf("unexpected bulk item update")
}

func (r *installHTTPRepository) CreateFieldDefinition(_ context.Context, v productivity.FieldDefinition) error {
	r.fields[v.ID] = v

	return nil
}

func (r *installHTTPRepository) GetFieldDefinition(
	_ context.Context,
	owner, id string,
) (productivity.FieldDefinition, error) {
	v, ok := r.fields[id]
	if !ok || v.OwnerID != owner {
		return productivity.FieldDefinition{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *installHTTPRepository) ListFieldDefinitions(
	_ context.Context,
	owner, listID string,
	f productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	out := []productivity.FieldDefinition{}

	for _, v := range r.fields {
		if v.OwnerID == owner && v.ListID == listID && (f.Archived == nil || v.IsArchived() == *f.Archived) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *installHTTPRepository) UpdateFieldDefinition(_ context.Context, v productivity.FieldDefinition) error {
	old, ok := r.fields[v.ID]
	if !ok {
		return domain.ErrNotFound
	}

	if v.Version != old.Version+1 {
		return domain.ErrConflict
	}

	r.fields[v.ID] = v

	return nil
}

func (r *installHTTPRepository) CreateView(_ context.Context, v productivity.SavedView) error {
	if _, exists := r.views[v.ID]; exists {
		return domain.ErrConflict
	}

	r.views[v.ID] = v

	return nil
}

func (r *installHTTPRepository) EnsureView(
	_ context.Context,
	v productivity.SavedView,
) (productivity.SavedView, bool, error) {
	if current, ok := r.views[v.ID]; ok && current.OwnerID == v.OwnerID {
		return current, false, nil
	}

	r.views[v.ID] = v

	return v, true, nil
}

func (r *installHTTPRepository) GetView(_ context.Context, owner, id string) (productivity.SavedView, error) {
	v, ok := r.views[id]
	if !ok || v.OwnerID != owner {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *installHTTPRepository) ListViews(
	_ context.Context,
	owner string,
	f productivity.Filter,
) ([]productivity.SavedView, error) {
	out := []productivity.SavedView{}

	for _, v := range r.views {
		if v.OwnerID == owner && (f.Archived == nil || v.IsArchived() == *f.Archived) &&
			(f.Domain == "" || f.Domain == v.Domain) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *installHTTPRepository) UpdateView(_ context.Context, v productivity.SavedView) error {
	old, ok := r.views[v.ID]
	if !ok {
		return domain.ErrNotFound
	}

	if v.Version != old.Version+1 {
		return domain.ErrConflict
	}

	r.views[v.ID] = v

	return nil
}

func (*installHTTPRepository) CreateList(context.Context, productivity.FollowUpList) error {
	return fmt.Errorf("unexpected follow-up list creation")
}

func (*installHTTPRepository) GetList(context.Context, string, string) (productivity.FollowUpList, error) {
	return productivity.FollowUpList{}, domain.ErrNotFound
}

func (*installHTTPRepository) ListLists(
	context.Context,
	string,
	productivity.Filter,
) ([]productivity.FollowUpList, error) {
	return []productivity.FollowUpList{}, nil
}

func (*installHTTPRepository) UpdateList(context.Context, productivity.FollowUpList) error {
	return fmt.Errorf("unexpected follow-up list update")
}

func TestProductivityInstallHTTPIsIdempotentAndPreservesListCustomization(t *testing.T) {
	repository := newInstallHTTPRepository()
	viewRepository := repository

	server := testRouterWithRuntimeAndQuotes(
		t,
		&memoryPurchases{},
		&memoryQuotes{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
			},
		},
		func(h *Handler) {
			clock := fixedClock{}
			organization := productivity.NewOrganizationService(repository, clock)
			views := productivity.NewService(viewRepository, viewRepository, clock)
			ConfigureStarter(h, starter.NewService(
				&starterMemory{}, organization, h.productivityConfiguration, views, clock,
			))
		},
	)
	defer server.Close()

	post := func() (*http.Response, error) {
		return http.Post(
			server.URL+"/api/v1/productivity/install",
			"application/json",
			strings.NewReader(`{"workspaceId":"space-1","listId":"list-1"}`),
		)
	}

	first, err := post()
	if err != nil {
		t.Fatal(err)
	}

	firstRaw, _ := io.ReadAll(first.Body)
	first.Body = io.NopCloser(strings.NewReader(string(firstRaw)))

	var report starter.InstallReport
	if err = json.NewDecoder(first.Body).Decode(&report); err != nil {
		_ = first.Body.Close()

		t.Fatal(err)
	}

	_ = first.Body.Close()

	if first.StatusCode != http.StatusOK || len(report.Actions) != 8 {
		t.Fatalf("installation response %d: %#v: %s", first.StatusCode, report, firstRaw)
	}

	if len(repository.list.Statuses) == 0 || len(repository.list.Commands) == 0 || len(repository.fields) != 1 ||
		len(repository.views) != 3 {
		t.Fatalf(
			"defaults were not installed: list=%#v fields=%d views=%d",
			repository.list,
			len(repository.fields),
			len(repository.views),
		)
	}

	// Items refer to a type by its name.
	if !slices.Equal(repository.list.Statuses, productivity.DefaultStatuses()) ||
		repository.list.Commands[0].Label != "New task" || repository.list.Commands[0].ItemType != "Task" {
		t.Fatalf("installed defaults are not the built-in English ones: %#v", repository.list)
	}

	repository.list.Commands = append(
		repository.list.Commands,
		productivity.ListCommand{ID: "custom", Label: "Custom", Kind: "open-list", TargetID: "other"},
	)
	customStatus := []productivity.ListStatus{{Name: "Mon statut", Group: productivity.StatusActive}}
	repository.list.Statuses = customStatus

	second, err := post()
	if err != nil {
		t.Fatal(err)
	}

	if err = json.NewDecoder(second.Body).Decode(&report); err != nil {
		_ = second.Body.Close()

		t.Fatal(err)
	}

	_ = second.Body.Close()

	if second.StatusCode != http.StatusOK || len(repository.list.Commands) != 2 ||
		repository.list.Commands[1].ID != "custom" ||
		repository.list.Statuses[0].Name != "Mon statut" ||
		len(repository.fields) != 1 ||
		len(repository.views) != 3 {
		t.Fatalf(
			"installation overwrote customization or duplicated defaults: report=%#v list=%#v fields=%d views=%d",
			report,
			repository.list,
			len(repository.fields),
			len(repository.views),
		)
	}
}

var (
	_ productivity.OrganizationRepository = (*installHTTPRepository)(nil)
	_ productivity.SavedViewRepository    = (*installHTTPRepository)(nil)
	_ productivity.FollowUpListRepository = (*installHTTPRepository)(nil)
)
