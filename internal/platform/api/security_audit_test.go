package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/securityaudit"
)

type auditRepositoryStub struct {
	owner     string
	filter    securityaudit.Filter
	events    []securityaudit.Event
	createErr error
}

func (r *auditRepositoryStub) Create(_ context.Context, event securityaudit.Event) error {
	if r.createErr != nil {
		return r.createErr
	}

	r.events = append(r.events, event)

	return nil
}

func (r *auditRepositoryStub) List(
	_ context.Context,
	owner string,
	filter securityaudit.Filter,
) ([]securityaudit.Event, error) {
	r.owner, r.filter = owner, filter

	return r.events, nil
}

func TestSensitiveAPIWriteAuditClassification(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodPut, "/api/v1/settings/runtime", "settings.update"},
		{http.MethodGet, "/api/v1/items/export", "data.export"},
		{http.MethodDelete, "/api/v1/items/{id}", "data.delete"},
		{http.MethodPost, "/api/v1/items/{id}/archive", "data.delete"},
		{http.MethodPut, "/api/v1/items/{id}", ""},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			if got := auditAction(test.method, test.path); got != test.want {
				t.Fatalf("auditAction() = %q, want %q", got, test.want)
			}
		})
	}

	if !isExportPath("/api/v1/reports/export") {
		t.Fatal("export path was not identified")
	}
}

func TestSensitiveWriteFailsClosedWhenAuditCannotBeRecorded(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repository := &auditRepositoryStub{createErr: errors.New("audit storage unavailable")}
	handler := &Handler{securityAudit: securityaudit.NewService(repository)}
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/items/123", nil)
	context.Set("user_email", "owner@example.com")

	if handler.auditSensitiveRequest(context) {
		t.Fatal("sensitive mutation allowed while its audit intent could not be persisted")
	}

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}

	if len(repository.events) != 0 {
		t.Fatalf("audit repository unexpectedly recorded events: %+v", repository.events)
	}
}

func TestAuditReadRequiresAuthenticatedOwnerAndFiltersWithoutLeakingOwnerID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repository := &auditRepositoryStub{
		events: []securityaudit.Event{{
			ID: "event-id", OwnerID: "owner@example.com", Actor: "mcp:client",
			Action: "mcp.write", Resource: "girdra_update_list", Outcome: "success",
			CreatedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		}},
	}
	handler := &Handler{securityAudit: securityaudit.NewService(repository)}
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(
		http.MethodGet,
		"/api/auth/audit?action=mcp.write&limit=12&from=2026-03-01T00%3A00%3A00Z",
		nil,
	)
	context.Set("user_email", "owner@example.com")
	handler.listSecurityAudit(context)

	if context.Writer.Status() != http.StatusOK {
		t.Fatalf("audit status = %d, want 200", context.Writer.Status())
	}

	if repository.owner != "owner@example.com" || repository.filter.Action != "mcp.write" ||
		repository.filter.Limit != 12 || repository.filter.From == nil {
		t.Fatalf("audit scope/filter = (%q, %+v)", repository.owner, repository.filter)
	}

	if bytes.Contains(recorder.Body.Bytes(), []byte("owner@example.com")) {
		t.Fatalf("audit response data contains the owner field: %s", recorder.Body.String())
	}

	context, _ = gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/api/auth/audit", nil)
	handler.listSecurityAudit(context)

	if context.Writer.Status() != http.StatusUnauthorized {
		t.Fatalf("unauthenticated audit status = %d, want 401", context.Writer.Status())
	}
}
