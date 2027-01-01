package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

type householdAppRegistry struct {
	applications []oidcclient.Client
}

func (r householdAppRegistry) Create(_ context.Context, _ oidcclient.Client) error { return nil }
func (r householdAppRegistry) List(_ context.Context) ([]oidcclient.Client, error) {
	return r.applications, nil
}

func (r householdAppRegistry) Get(_ context.Context, _ string) (oidcclient.Client, error) {
	return oidcclient.Client{}, nil
}

func (r householdAppRegistry) Save(
	_ context.Context,
	_ oidcclient.Client,
	_ uint64,
) (oidcclient.Client, error) {
	return oidcclient.Client{}, nil
}

func TestHouseholdApplicationAccessIsExplicitAndAudited(t *testing.T) {
	repository := &memoryHouseholdMembers{}
	audit := &auditRepositoryStub{}
	now := time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
	archivedAt := now
	applications := oidcclient.NewService(householdAppRegistry{applications: []oidcclient.Client{
		{Key: "chores", Name: "Chores"},
		{Key: "disabled", Name: "Disabled", ArchivedAt: &archivedAt},
	}})

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			AppDomain:     "girdra.example.com",
			Version:       1,
			UpdatedAt:     now,
		}},
		func(h *Handler) {
			ConfigureHousehold(h, household.NewService(repository, nil, nil))
			ConfigureOIDCApplications(h, applications)
			h.securityAudit = securityaudit.NewService(audit)
		},
	)
	defer server.Close()

	status, listed := sendJSON(t, http.MethodGet, server.URL+"/api/v1/household/applications", "")

	available, _ := listed["applications"].([]any)
	if status != http.StatusOK || len(available) != 1 {
		t.Fatalf("available applications = %d %v, want only the active application", status, listed)
	}

	status, invited := sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"camille@example.com","role":"member"}`,
	)

	member, _ := invited["member"].(map[string]any)

	apps, _ := member["apps"].([]any)
	if status != http.StatusOK || len(apps) != 0 {
		t.Fatalf("new member access = %d %v, want no application grants by default", status, invited)
	}

	id, _ := member["id"].(string)
	status, granted := sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","apps":["chores"],"version":1}`,
	)

	grants, _ := granted["apps"].([]any)
	if status != http.StatusOK || len(grants) != 1 || grants[0] != "chores" {
		t.Fatalf("grant = %d %v, want explicit chores access", status, granted)
	}

	if len(audit.events) != 2 {
		t.Fatalf("audit events = %+v, want start and success", audit.events)
	}

	for index, outcome := range []string{"started", "success"} {
		event := audit.events[index]
		if event.Action != "household.application.grant" ||
			event.Resource != "camille@example.com:chores" ||
			event.Actor != "development@local" || event.Outcome != outcome {
			t.Fatalf("audit event %d = %+v, want grant/%s for owner and member/app", index, event, outcome)
		}
	}

	status, _ = sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","apps":["disabled"],"version":2}`,
	)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("inactive application grant status = %d, want 422", status)
	}
}
