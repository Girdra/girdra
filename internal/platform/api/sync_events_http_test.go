package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/live"
)

type syncJournalReaderFake struct {
	events    []live.JournalEvent
	head      uint64
	err       error
	ownerID   string
	workspace string
	after     uint64
	limit     int64
	called    bool
}

func (f *syncJournalReaderFake) ReadAfter(
	_ context.Context,
	ownerID, workspaceID string,
	after uint64,
	limit int64,
) ([]live.JournalEvent, uint64, error) {
	f.called = true
	f.ownerID = ownerID
	f.workspace = workspaceID
	f.after = after
	f.limit = limit

	return f.events, f.head, f.err
}

func syncEventsRouter(reader syncJournalReader, owner func(*gin.Context) (string, error)) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterSyncEvents(router.Group("/api/v1"), reader, owner)

	return router
}

func TestSyncEventsUsesAuthenticatedOwnerAndReturnsCursorHeadAndEvents(t *testing.T) {
	event := live.JournalEvent{
		ID:          "event-1",
		OwnerID:     "authenticated-owner",
		WorkspaceID: "workspace-1",
		Seq:         8,
		Entity:      "item",
		EntityID:    "item-1",
		Version:     3,
		Operation:   "updated",
		OccurredAt:  time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC),
	}
	reader := &syncJournalReaderFake{events: []live.JournalEvent{event}, head: 11}
	router := syncEventsRouter(reader, func(*gin.Context) (string, error) {
		return "authenticated-owner", nil
	})

	response := httptest.NewRecorder()
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/sync/events?workspaceId=workspace-1&after=7&limit=20&ownerId=attacker",
		nil,
	)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	if !reader.called || reader.ownerID != "authenticated-owner" {
		t.Fatalf("reader owner = %q (called %v), want authenticated owner", reader.ownerID, reader.called)
	}

	if reader.workspace != "workspace-1" || reader.after != 7 || reader.limit != 20 {
		t.Fatalf("ReadAfter args = workspace %q, after %d, limit %d", reader.workspace, reader.after, reader.limit)
	}

	var body struct {
		Events  []live.JournalEvent `json:"events"`
		HeadSeq uint64              `json:"headSeq"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.HeadSeq != 11 || len(body.Events) != 1 ||
		strings.Contains(response.Body.String(), `"ownerId"`) ||
		strings.Contains(response.Body.String(), `"id":"event-1"`) {
		t.Fatalf("response = head %d, events %+v", body.HeadSeq, body.Events)
	}
}

func TestSyncEventsRequiresWorkspaceID(t *testing.T) {
	reader := &syncJournalReaderFake{}
	router := syncEventsRouter(reader, func(*gin.Context) (string, error) {
		return "owner-1", nil
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sync/events", nil))

	assertSyncEventsProblem(t, response, http.StatusBadRequest)

	if reader.called {
		t.Fatal("ReadAfter called without workspaceId")
	}
}

func TestSyncEventsRejectsInvalidCursorAndLimit(t *testing.T) {
	for _, query := range []string{
		"workspaceId=workspace-1&after=not-a-number",
		"workspaceId=workspace-1&after=-1",
		"workspaceId=workspace-1&limit=0",
		"workspaceId=workspace-1&limit=501",
		"workspaceId=workspace-1&limit=invalid",
	} {
		t.Run(query, func(t *testing.T) {
			reader := &syncJournalReaderFake{}
			router := syncEventsRouter(reader, func(*gin.Context) (string, error) {
				return "owner-1", nil
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sync/events?"+query, nil))

			assertSyncEventsProblem(t, response, http.StatusBadRequest)

			if reader.called {
				t.Fatal("ReadAfter called for invalid query")
			}
		})
	}
}

func TestSyncEventsMapsExpiredCursorAndInternalError(t *testing.T) {
	for _, test := range []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "expired cursor", err: live.ErrSyncCursorExpired, wantStatus: http.StatusGone},
		{name: "internal error", err: errors.New("storage failure"), wantStatus: http.StatusInternalServerError},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &syncJournalReaderFake{err: test.err}
			router := syncEventsRouter(reader, func(*gin.Context) (string, error) {
				return "owner-1", nil
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(
				response,
				httptest.NewRequest(http.MethodGet, "/api/v1/sync/events?workspaceId=workspace-1", nil),
			)

			assertSyncEventsProblem(t, response, test.wantStatus)

			if !reader.called {
				t.Fatal("ReadAfter was not called")
			}
		})
	}
}

func TestSyncEventsRequiresAuthenticatedOwner(t *testing.T) {
	reader := &syncJournalReaderFake{}
	router := syncEventsRouter(reader, func(*gin.Context) (string, error) {
		return "", errors.New("unauthenticated")
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/sync/events?workspaceId=workspace-1&ownerId=attacker", nil),
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}

	if reader.called {
		t.Fatal("ReadAfter called without an authenticated owner")
	}
}

func assertSyncEventsProblem(t *testing.T, response *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()

	var body struct {
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}

	err := json.NewDecoder(response.Body).Decode(&body)
	if response.Code != wantStatus || err != nil || body.Status != wantStatus || body.Title == "" || body.Detail == "" {
		t.Fatalf(
			"response status = %d, problem = %+v, decode error = %v",
			response.Code,
			body,
			err,
		)
	}
}
