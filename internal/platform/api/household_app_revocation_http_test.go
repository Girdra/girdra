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

func TestHouseholdApplicationAccessRemovalAndMemberRevocationAreAudited(t *testing.T) {
	repository := &memoryHouseholdMembers{}
	audit := &auditRepositoryStub{}
	now := time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)
	applications := oidcclient.NewService(householdAppRegistry{applications: []oidcclient.Client{
		{Key: "chores", Name: "Chores"},
	}})
	revocations := &recordingHouseholdAppRevocations{}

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
			ConfigureHousehold(h, household.NewService(repository, nil, nil).
				WithApplicationSessions(revocations))
			ConfigureOIDCApplications(h, applications)
			h.securityAudit = securityaudit.NewService(audit)
		},
	)
	defer server.Close()

	status, invited := sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"camille@example.com","role":"member"}`,
	)

	member, _ := invited["member"].(map[string]any)
	if status != http.StatusOK {
		t.Fatalf("invite = %d %v", status, invited)
	}

	id, _ := member["id"].(string)

	status, _ = sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","apps":["chores"],"version":1}`,
	)
	if status != http.StatusOK {
		t.Fatalf("grant = %d", status)
	}

	status, removed := sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","apps":[],"version":2}`,
	)

	grants, _ := removed["apps"].([]any)
	if status != http.StatusOK || len(grants) != 0 {
		t.Fatalf("remove application access = %d %v", status, removed)
	}

	if len(revocations.values) != 1 || revocations.values[0] != "camille@example.com:chores" {
		t.Fatalf("application revocations after access removal = %v", revocations.values)
	}

	assertApplicationRevocationAudit(t, audit.events, 2)

	status, _ = sendJSON(
		t, http.MethodPut, server.URL+"/api/v1/household/members/"+id,
		`{"role":"member","apps":["chores"],"version":3}`,
	)
	if status != http.StatusOK {
		t.Fatalf("re-grant = %d", status)
	}

	status, revoked := sendJSON(
		t, http.MethodPost, server.URL+"/api/v1/household/members/"+id+"/revoke",
		`{"version":4}`,
	)
	if status != http.StatusOK || revoked["archivedAt"] == nil {
		t.Fatalf("revoke member = %d %v", status, revoked)
	}

	if len(revocations.values) != 2 || revocations.values[1] != "camille@example.com:chores" {
		t.Fatalf("application revocations after member revocation = %v", revocations.values)
	}

	assertApplicationRevocationAudit(t, audit.events, 6)
}

type recordingHouseholdAppRevocations struct {
	values []string
}

func (r *recordingHouseholdAppRevocations) RevokeApplication(
	_ context.Context,
	email, clientKey string,
	_ time.Time,
) error {
	r.values = append(r.values, email+":"+clientKey)

	return nil
}

func assertApplicationRevocationAudit(t *testing.T, events []securityaudit.Event, start int) {
	t.Helper()

	if len(events) < start+2 {
		t.Fatalf("audit events = %+v, want revocation started and success", events)
	}

	for offset, outcome := range []string{"started", "success"} {
		event := events[start+offset]
		if event.Action != "household.application.revoke" ||
			event.Resource != "camille@example.com:chores" ||
			event.Actor != "development@local" || event.Outcome != outcome ||
			event.CreatedAt.IsZero() {
			t.Fatalf("revocation audit event %d = %+v, want %s", start+offset, event, outcome)
		}
	}
}
