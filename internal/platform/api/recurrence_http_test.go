package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/config"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/recurrence"
	"girdra.dev/girdra/internal/settings"
)

type recurrenceHTTPRules struct {
	mu    sync.Mutex
	rules map[string]recurrence.Rule
}

func (r *recurrenceHTTPRules) Create(_ context.Context, v recurrence.Rule) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if v.IdempotencyKey != "" {
		for _, existing := range r.rules {
			if existing.OwnerID == v.OwnerID && existing.Target == v.Target &&
				existing.TargetID == v.TargetID && existing.IdempotencyKey == v.IdempotencyKey {
				return domain.ErrConflict
			}
		}
	}

	r.rules[v.ID] = v

	return nil
}

func (r *recurrenceHTTPRules) Get(_ context.Context, id string) (recurrence.Rule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, ok := r.rules[id]
	if !ok {
		return recurrence.Rule{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *recurrenceHTTPRules) GetByIdempotencyKey(
	_ context.Context,
	owner string,
	target recurrence.Target,
	targetID, key string,
) (recurrence.Rule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, rule := range r.rules {
		if rule.OwnerID == owner && rule.Target == target &&
			rule.TargetID == targetID && rule.IdempotencyKey == key {
			return rule, nil
		}
	}

	return recurrence.Rule{}, domain.ErrNotFound
}

func (r *recurrenceHTTPRules) ListActive(context.Context) ([]recurrence.Rule, error) { return nil, nil }

func (r *recurrenceHTTPRules) ListByTarget(
	_ context.Context,
	owner string,
	target recurrence.Target,
	targetID string,
) ([]recurrence.Rule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := []recurrence.Rule{}

	for _, v := range r.rules {
		if v.OwnerID == owner && v.Target == target && v.TargetID == targetID {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *recurrenceHTTPRules) Update(_ context.Context, v recurrence.Rule) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.rules[v.ID] = v

	return nil
}

type recurrenceHTTPOccurrences struct{}

func (recurrenceHTTPOccurrences) CreateIfAbsent(context.Context, recurrence.Occurrence) (bool, error) {
	return true, nil
}
func (recurrenceHTTPOccurrences) CountByRule(context.Context, string) (int, error) { return 0, nil }
func (recurrenceHTTPOccurrences) LastByRule(context.Context, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (recurrenceHTTPOccurrences) Get(context.Context, string, time.Time) (recurrence.Occurrence, bool, error) {
	return recurrence.Occurrence{}, false, nil
}

func recurrenceHTTPServer(t *testing.T, configure ...func(*Handler)) *httptest.Server {
	t.Helper()

	service := recurrence.NewService(
		&recurrenceHTTPRules{rules: map[string]recurrence.Rule{}},
		recurrenceHTTPOccurrences{},
		fixedClock{},
	)
	setup := []func(*Handler){func(h *Handler) { h.recurrences = service }}
	setup = append(setup, configure...)

	return testRouterWithRuntimeAndQuotes(
		t,
		&memoryPurchases{},
		&memoryQuotes{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		setup...,
	)
}

type recurrenceHTTPOrganizationRepository struct {
	productivity.OrganizationRepository
	list productivity.OrganizationList
}

func (r recurrenceHTTPOrganizationRepository) GetOrganizationList(
	context.Context,
	string,
	string,
) (productivity.OrganizationList, error) {
	return r.list, nil
}

const weeklyRule = `{"workspaceId":"space-1","target":"task","targetId":"item-1","itemId":"item-1",` +
	`"listId":"list-1","title":"Relever","timezone":"UTC","strategy":"reuse_task","frequency":"weekly",` +
	`"interval":1,"weekdays":[1,4],"startAt":"2026-03-02T08:00:00Z",` +
	`"idempotencyKey":"maintenance-recurrence:item-1"}`

func TestRecurrenceRulesHTTPValidatesAndPersistsTriggerStatus(t *testing.T) {
	organization := productivity.NewOrganizationService(
		recurrenceHTTPOrganizationRepository{
			list: productivity.OrganizationList{
				ID:       "list-1",
				Statuses: []productivity.ListStatus{{Name: "À tester"}},
			},
		},
		fixedClock{},
	)

	server := recurrenceHTTPServer(t, func(h *Handler) { h.organization = organization })
	defer server.Close()

	body := `{"workspaceId":"space-1","target":"task","targetId":"item-1","listId":"list-1",` +
		`"title":"Relever","timezone":"UTC","strategy":"new_task","frequency":"weekly",` +
		`"interval":1,"weekdays":[1],"startAt":"2026-03-02T08:00:00Z",` +
		`"triggerStatus":"À tester"}`

	var created recurrenceRuleBody
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules",
		body,
		&created,
	); status != http.StatusOK || created.TriggerStatus != "À tester" ||
		created.Strategy != recurrence.NewTask {
		t.Fatalf("règle par statut: status=%d body=%+v", status, created)
	}

	invalid := bytes.ReplaceAll([]byte(body), []byte("À tester"), []byte("Statut supprimé"))
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules",
		string(invalid),
		nil,
	); status != http.StatusUnprocessableEntity {
		t.Fatalf("un statut absent de la liste doit être refusé: status=%d", status)
	}
}

func TestRecurrenceRulesHTTPLifecycleAndLink(t *testing.T) {
	server := recurrenceHTTPServer(t)
	defer server.Close()

	var created struct {
		ID       string
		Version  uint64
		Strategy string
	}
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules",
		weeklyRule,
		&created,
	); status != http.StatusOK ||
		created.ID == "" ||
		created.Strategy != "reuse_task" {
		t.Fatalf("création: status=%d body=%+v", status, created)
	}

	var replay struct{ ID string }
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules",
		weeklyRule,
		&replay,
	); status != http.StatusOK || replay.ID != created.ID {
		t.Fatalf("rejeu idempotent: status=%d replay=%+v, first=%+v", status, replay, created)
	}

	var found []recurrenceRuleBody
	if status := callJSON(t, server, http.MethodGet,
		"/api/v1/recurrence-rules?target=task&targetId=item-1", "", &found); status != http.StatusOK ||
		len(found) != 1 || found[0].ID != created.ID || found[0].Strategy != recurrence.ReuseTask {
		t.Fatalf("la règle doit se retrouver par son item: status=%d %+v", status, found)
	}

	var other []recurrenceRuleBody
	if status := callJSON(t, server, http.MethodGet,
		"/api/v1/recurrence-rules?target=task&targetId=autre", "", &other); status != http.StatusOK || len(other) != 0 {
		t.Fatalf("un autre item n'a aucune règle: status=%d %+v", status, other)
	}

	var paused recurrenceRuleBody
	if status := callJSON(t, server, http.MethodPost, "/api/v1/recurrence-rules/"+created.ID+"/pause",
		`{"version":1}`, &paused); status != http.StatusOK || !paused.Paused || paused.Version != 2 {
		t.Fatalf("pause: status=%d %+v", status, paused)
	}

	if status := callJSON(t, server, http.MethodPost, "/api/v1/recurrence-rules/"+created.ID+"/resume",
		`{"version":1}`, nil); status != http.StatusConflict {
		t.Fatalf("une version périmée doit être refusée: status=%d", status)
	}

	var resumed recurrenceRuleBody
	if status := callJSON(t, server, http.MethodPost, "/api/v1/recurrence-rules/"+created.ID+"/resume",
		`{"version":2}`, &resumed); status != http.StatusOK || resumed.Paused {
		t.Fatalf("reprise: status=%d %+v", status, resumed)
	}

	var archived recurrenceRuleBody
	if status := callJSON(t, server, http.MethodPost, "/api/v1/recurrence-rules/"+created.ID+"/archive",
		`{"version":3}`, &archived); status != http.StatusOK || archived.ArchivedAt == nil {
		t.Fatalf("archivage: status=%d %+v", status, archived)
	}

	var active []recurrenceRuleBody
	if status := callJSON(t, server, http.MethodGet,
		"/api/v1/recurrence-rules?target=task&targetId=item-1&archived=false", "", &active); status != http.StatusOK ||
		len(active) != 0 {
		t.Fatalf("une règle archivée n'est plus active: status=%d %+v", status, active)
	}

	var restored recurrenceRuleBody
	if status := callJSON(t, server, http.MethodPost, "/api/v1/recurrence-rules/"+created.ID+"/restore",
		`{"version":4}`, &restored); status != http.StatusOK || restored.ArchivedAt != nil {
		t.Fatalf("restauration: status=%d %+v", status, restored)
	}
}

func TestRecurrencePreviewHTTPComputesServerSide(t *testing.T) {
	server := recurrenceHTTPServer(t)
	defer server.Close()

	var preview struct {
		Occurrences []time.Time `json:"occurrences"`
	}

	body := `{"rule":` + weeklyRule + `,"count":3}`
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules/preview",
		body,
		&preview,
	); status != http.StatusOK ||
		len(preview.Occurrences) != 3 {
		t.Fatalf("aperçu: status=%d %+v", status, preview)
	}

	want := []string{"2026-03-02T08:00:00Z", "2026-03-05T08:00:00Z", "2026-03-09T08:00:00Z"}
	for i, at := range preview.Occurrences {
		if at.Format(time.RFC3339) != want[i] {
			t.Fatalf("occurrence %d: %s, attendu %s", i, at.Format(time.RFC3339), want[i])
		}
	}

	invalid := `{"rule":{"workspaceId":"space-1","target":"task","targetId":"item-1","itemId":"item-1","listId":"l",` +
		`"title":"T","timezone":"UTC","strategy":"reuse_task","frequency":"weekly","interval":1,` +
		`"startAt":"2026-03-02T08:00:00Z"}}`
	if status := callJSON(
		t,
		server,
		http.MethodPost,
		"/api/v1/recurrence-rules/preview",
		invalid,
		nil,
	); status != http.StatusUnprocessableEntity {
		t.Fatalf("un brouillon invalide doit être refusé: status=%d", status)
	}
}

func callJSON(t *testing.T, server *httptest.Server, method, path, body string, into any) int {
	t.Helper()

	request, err := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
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
	if into != nil && response.StatusCode < http.StatusMultipleChoices {
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatalf("réponse illisible %s: %v", raw, err)
		}
	}

	return response.StatusCode
}
