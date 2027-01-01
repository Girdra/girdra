package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

type memoryHouseholdMembers struct {
	mu     sync.Mutex
	values []household.Member
}

func (r *memoryHouseholdMembers) Create(_ context.Context, value household.Member) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.values = append(r.values, value)

	return nil
}

func (r *memoryHouseholdMembers) find(match func(household.Member) bool) (household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if match(value) {
			return value, nil
		}
	}

	return household.Member{}, domain.ErrNotFound
}

func (r *memoryHouseholdMembers) Get(_ context.Context, ownerID, id string) (household.Member, error) {
	return r.find(func(value household.Member) bool { return value.OwnerID == ownerID && value.ID == id })
}

func (r *memoryHouseholdMembers) FindByEmail(_ context.Context, ownerID, email string) (household.Member, error) {
	return r.find(func(value household.Member) bool { return value.OwnerID == ownerID && value.Email == email })
}

func (r *memoryHouseholdMembers) List(_ context.Context, ownerID string) ([]household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []household.Member{}

	for _, value := range r.values {
		if value.OwnerID == ownerID {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *memoryHouseholdMembers) Update(
	_ context.Context,
	value household.Member,
	expected uint64,
) (household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for index, current := range r.values {
		if current.ID == value.ID && current.Version == expected {
			value.Version = expected + 1
			r.values[index] = value

			return value, nil
		}
	}

	return household.Member{}, domain.ErrConflict
}

type householdOIDCApplications struct{ client oidcclient.Client }

func (r householdOIDCApplications) Create(context.Context, oidcclient.Client) error { return nil }
func (r householdOIDCApplications) List(context.Context) ([]oidcclient.Client, error) {
	return []oidcclient.Client{r.client}, nil
}

func (r householdOIDCApplications) Get(context.Context, string) (oidcclient.Client, error) {
	return r.client, nil
}

func (r householdOIDCApplications) Save(
	_ context.Context, value oidcclient.Client, _ uint64,
) (oidcclient.Client, error) {
	return value, nil
}

func sendJSON(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()

	request, err := http.NewRequest(method, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var decoded map[string]any

	_ = json.NewDecoder(response.Body).Decode(&decoded)

	return response.StatusCode, decoded
}

func TestHouseholdHTTPInvitesUpdatesAndRevokesMembers(t *testing.T) {
	repository := &memoryHouseholdMembers{}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			AppDomain:     "girdra.example.com",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigureHousehold(h, household.NewService(repository, nil, nil)) },
	)
	defer server.Close()

	status, invited := sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"Camille@Example.com","role":"member"}`,
	)
	if status != http.StatusOK || invited["link"] != "https://girdra.example.com/login" ||
		invited["mailSent"] != false {
		t.Fatalf("invite = %d %v", status, invited)
	}

	member, _ := invited["member"].(map[string]any)
	if member["email"] != "camille@example.com" || member["status"] != "invited" {
		t.Fatalf("invited member = %v", member)
	}

	id, _ := member["id"].(string)

	status, _ = sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"camille@example.com","role":"admin"}`,
	)
	if status != http.StatusConflict {
		t.Fatalf("second invitation status = %d", status)
	}

	status, updated := sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"reader","version":1}`,
	)
	if status != http.StatusOK || updated["role"] != "reader" {
		t.Fatalf("update = %d %v", status, updated)
	}

	status, listed := sendJSON(t, http.MethodGet, server.URL+"/api/v1/household/members", "")

	members, _ := listed["members"].([]any)
	if status != http.StatusOK || len(members) != 2 {
		t.Fatalf("list = %d %v", status, listed)
	}

	if first, _ := members[0].(map[string]any); first["role"] != "owner" {
		t.Fatalf("the owner comes first: %v", members)
	}

	status, revoked := sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members/"+id+"/revoke", `{"version":2}`,
	)
	if status != http.StatusOK || revoked["archivedAt"] == nil {
		t.Fatalf("revoke = %d %v", status, revoked)
	}
}

func TestHouseholdHTTPResolvesAndAuditsApplicationRoleOverrides(t *testing.T) {
	repository := &memoryHouseholdMembers{}
	applications := oidcclient.NewService(householdOIDCApplications{client: oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores", Version: 1,
		ApplicationRoles: []string{"administrator", "contributor"},
		RoleMappings:     map[string]string{"member": "contributor"},
	}})
	audit := &auditRepositoryStub{}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			AppDomain:     "girdra.example.com",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) {
			ConfigureHousehold(h, household.NewService(repository, nil, nil))
			ConfigureOIDCApplications(h, applications)
			h.securityAudit = securityaudit.NewService(audit)
		},
	)
	defer server.Close()

	status, invited := sendJSON(t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"camille@example.com","role":"member"}`)
	if status != http.StatusOK {
		t.Fatalf("invite = %d: %v", status, invited)
	}

	member, ok := invited["member"].(map[string]any)
	if !ok {
		t.Fatalf("invite member = %#v", invited["member"])
	}

	id, ok := member["id"].(string)
	if !ok {
		t.Fatalf("member id = %#v", member["id"])
	}

	status, updated := sendJSON(t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","applicationRoleOverrides":{"chores":"administrator"},"version":1}`)
	if status != http.StatusOK {
		t.Fatalf("override update = %d: %v", status, updated)
	}

	resolvedRoles, ok := updated["resolvedApplicationRoles"].(map[string]any)
	if !ok {
		t.Fatalf("resolved application roles = %#v", updated["resolvedApplicationRoles"])
	}

	resolved, ok := resolvedRoles["chores"].(map[string]any)
	if !ok {
		t.Fatalf("resolved chores role = %#v", resolvedRoles["chores"])
	}

	if resolved["role"] != "administrator" || resolved["origin"] != "override" ||
		len(audit.events) != 2 || audit.events[0].Outcome != "started" || audit.events[1].Outcome != "success" {
		t.Fatalf("resolved role or audit = %v, %+v", resolved, audit.events)
	}

	status, updated = sendJSON(t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","applicationRoleOverrides":{},"version":2}`)
	if status != http.StatusOK {
		t.Fatalf("clear override = %d: %v", status, updated)
	}

	resolvedRoles, ok = updated["resolvedApplicationRoles"].(map[string]any)
	if !ok {
		t.Fatalf("resolved application roles after clearing = %#v", updated["resolvedApplicationRoles"])
	}

	resolved, ok = resolvedRoles["chores"].(map[string]any)
	if !ok {
		t.Fatalf("resolved chores role after clearing = %#v", resolvedRoles["chores"])
	}

	if resolved["role"] != "contributor" || resolved["origin"] != "mapping" {
		t.Fatalf("Girdra mapping was not restored: %v", resolved)
	}
}

func TestActorMayUseRefusesMembersByDefault(t *testing.T) {
	member := actor.Actor{Email: "m@example.com", Role: actor.RoleMember}
	reader := actor.Actor{Email: "r@example.com", Role: actor.RoleReader}
	admin := actor.Actor{Email: "a@example.com", Role: actor.RoleAdmin}
	owner := actor.Owner("o@example.com", "", "")

	cases := []struct {
		person       actor.Actor
		method, path string
		want         bool
	}{
		{owner, http.MethodPut, "/api/v1/settings/runtime", true},
		{admin, http.MethodPut, "/api/v1/settings/runtime", false},
		{admin, http.MethodGet, "/api/v1/settings", false},
		{admin, http.MethodGet, "/api/v1/payments", true},
		{admin, http.MethodPost, "/api/v1/household/members", true},
		{member, http.MethodGet, "/api/v1/household/members", true},
		{member, http.MethodPost, "/api/v1/household/members", false},
		{member, http.MethodGet, "/api/v1/items", true},
		{member, http.MethodGet, "/api/v1/items/i1", true},
		{member, http.MethodPut, "/api/v1/items/i1", true},
		{member, http.MethodPost, "/api/v1/items/i1/comments", true},
		{member, http.MethodPut, "/api/v1/items/i1/parent", false},
		{member, http.MethodGet, "/api/v1/items/i1/links", false},
		{member, http.MethodPost, "/api/v1/items/bulk-update", false},
		{member, http.MethodPost, "/api/v1/items/view-totals", false},
		{member, http.MethodGet, "/api/v1/items//comments", false},
		{member, http.MethodPost, "/api/v1/lists", false},
		{member, http.MethodGet, "/api/v1/access/grants", false},
		{member, http.MethodGet, "/api/v1/payments", false},
		{member, http.MethodGet, "/api/v1/sync/snapshot", false},
		{member, http.MethodPost, "/api/v1/notifications/n1/read", true},
		{member, http.MethodGet, "/api/v1/notifications", true},
		{member, http.MethodGet, "/api/v1/notification-subscriptions/config", true},
		{reader, http.MethodPut, "/api/v1/apps/preferences", true},
		{reader, http.MethodDelete, "/api/v1/notifications/n1", false},
		{actor.Actor{Email: "x@example.com", Role: "unknown"}, http.MethodGet, "/api/v1/household/members", false},
	}
	for _, tc := range cases {
		if got := actorMayUse(tc.person, tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s %s = %v, want %v", tc.person.Role, tc.method, tc.path, got, tc.want)
		}
	}
}

func TestHouseholdAccessGateAnswersForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		person := actor.Actor{Email: "m@example.com", Role: actor.RoleMember}
		c.Request = c.Request.WithContext(actor.With(c.Request.Context(), person))
		c.Next()
	}, householdAccessGate())
	router.GET("/api/v1/payments", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/api/v1/household/members", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/api/v1/notification-subscriptions/config", func(c *gin.Context) { c.Status(http.StatusOK) })

	for path, want := range map[string]int{
		"/api/v1/payments":                          http.StatusForbidden,
		"/api/v1/household/members":                 http.StatusOK,
		"/api/v1/notification-subscriptions/config": http.StatusOK,
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		if recorder.Code != want {
			t.Errorf("%s = %d, want %d", path, recorder.Code, want)
		}
	}

	bare := gin.New()
	bare.Use(householdAccessGate())
	bare.GET("/api/v1/household/members", func(c *gin.Context) { c.Status(http.StatusOK) })

	recorder := httptest.NewRecorder()
	bare.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/household/members", nil))

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("a request without actor must be refused, got %d", recorder.Code)
	}
}
