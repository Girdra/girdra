package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/live"
)

type streamJournalFake struct {
	mu      sync.Mutex
	events  []live.JournalEvent
	head    uint64
	err     error
	calls   int
	changed chan struct{}
}

func (f *streamJournalFake) ReadAfter(
	_ context.Context,
	_, _ string,
	after uint64,
	limit int64,
) ([]live.JournalEvent, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++
	if f.changed != nil {
		close(f.changed)
		f.changed = nil
	}

	if f.err != nil {
		return nil, f.head, f.err
	}

	var events []live.JournalEvent
	for _, event := range f.events {
		if event.Seq > after && int64(len(events)) < limit {
			events = append(events, event)
		}
	}

	return events, f.head, nil
}

type streamHubFake struct {
	subscription *live.WakeupSubscription
	subscribed   bool
}

func (h *streamHubFake) Subscribe(_, _ string) *live.WakeupSubscription {
	h.subscribed = true

	return h.subscription
}

func validStreamEvent(seq uint64) live.JournalEvent {
	return live.JournalEvent{
		OwnerID: "owner-1", WorkspaceID: "workspace-1", Seq: seq,
		Entity: "item", EntityID: "item-1", Version: 2, Operation: "updated",
		OccurredAt: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC),
	}
}

func streamRouter(
	reader syncJournalReader,
	hub syncStreamHub,
	owner func(*gin.Context) (string, error),
	onActive func(string, string),
) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterSyncEventStream(router.Group("/api/v1"), reader, hub, owner, onActive)

	return router
}

func TestSyncEventStreamAuthAndWorkspaceValidation(t *testing.T) {
	for _, test := range []struct {
		name       string
		owner      func(*gin.Context) (string, error)
		path       string
		wantStatus int
	}{
		{"unauthenticated", func(*gin.Context) (string, error) { return "", errors.New("no session") }, "/api/v1/sync/events/stream?workspaceId=x", http.StatusUnauthorized},
		{"missing workspace", func(*gin.Context) (string, error) { return "owner-1", nil }, "/api/v1/sync/events/stream", http.StatusBadRequest},
		{"bad cursor", func(*gin.Context) (string, error) { return "owner-1", nil }, "/api/v1/sync/events/stream?workspaceId=x&after=-1", http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &streamJournalFake{}
			router := streamRouter(reader, &streamHubFake{}, test.owner, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
}

func TestParseSyncStreamCursorPrefersLastEventID(t *testing.T) {
	for _, test := range []struct {
		last, after string
		want        uint64
		wantErr     bool
	}{
		{"", "12", 12, false},
		{"14", "12", 14, false},
		{"", "", 0, false},
		{" 2", "", 0, true},
		{"", "1.2", 0, true},
	} {
		got, err := parseSyncStreamCursor(test.last, test.after)
		if got != test.want || (err != nil) != test.wantErr {
			t.Fatalf("parseSyncStreamCursor(%q, %q) = %d, %v", test.last, test.after, got, err)
		}
	}
}

func TestSyncEventStreamReplaysOrderedCompactEventsAndSubscribesBeforeCatchup(t *testing.T) {
	reader := &streamJournalFake{
		events: []live.JournalEvent{validStreamEvent(3), validStreamEvent(1), validStreamEvent(2)},
		head:   3,
	}
	subscription := &live.WakeupSubscription{Events: make(chan uint64)}
	hub := &streamHubFake{subscription: subscription}
	response := httptest.NewRecorder()
	activeCalls := 0
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sync/events/stream?workspaceId=workspace-1&after=0", nil)

	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()

	request = request.WithContext(ctx)
	router := streamRouter(
		reader,
		hub,
		func(*gin.Context) (string, error) { return "owner-1", nil },
		func(owner, workspace string) {
			if owner != "owner-1" || workspace != "workspace-1" {
				t.Errorf("active scope = %q/%q", owner, workspace)
			}

			activeCalls++
		},
	)
	done := make(chan struct{})

	go func() {
		router.ServeHTTP(response, request)
		close(done)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stream did not stop after cancellation")
	}

	body := response.Body.String()

	if !hub.subscribed {
		t.Fatal("wakeup subscription was not established")
	}

	if activeCalls == 0 {
		t.Fatal("active-scope callback was not called")
	}

	if !strings.Contains(body, `"workspaceId":"workspace-1"`) {
		t.Fatalf("stream omitted workspace scope: %s", body)
	}

	positions := []int{
		strings.Index(body, "id: 1"),
		strings.Index(body, "id: 2"),
		strings.Index(body, "id: 3"),
	}
	if positions[0] < 0 || positions[1] < 0 || positions[2] < 0 ||
		positions[0] > positions[1] || positions[1] > positions[2] {
		t.Fatalf("events not replayed in sequence order:\n%s", body)
	}

	if strings.Contains(body, "ownerId") || strings.Contains(body, "actualPrice") ||
		strings.Contains(body, "businessPayload") {
		t.Fatalf("stream exposed forbidden fields: %s", body)
	}
}

// lockedRecorder protects the body read by the test while the stream writes to it.
type lockedRecorder struct {
	*httptest.ResponseRecorder
	mu sync.Mutex
}

func (r *lockedRecorder) Write(data []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.ResponseRecorder.Write(data)
}

func (r *lockedRecorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.Body.String()
}

func TestSyncEventStreamFallsBackToJournalPolling(t *testing.T) {
	previous := syncStreamPollInterval
	syncStreamPollInterval = 10 * time.Millisecond

	t.Cleanup(func() { syncStreamPollInterval = previous })

	reader := &streamJournalFake{}
	response := &lockedRecorder{ResponseRecorder: httptest.NewRecorder()}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sync/events/stream?workspaceId=workspace-1", nil)

	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()

	request = request.WithContext(ctx)
	router := streamRouter(
		reader,
		&streamHubFake{subscription: &live.WakeupSubscription{Events: make(chan uint64)}},
		func(*gin.Context) (string, error) {
			return "owner-1", nil
		},
		nil,
	)
	done := make(chan struct{})

	go func() {
		router.ServeHTTP(response, request)
		close(done)
	}()

	reader.mu.Lock()
	reader.events = []live.JournalEvent{validStreamEvent(1)}
	reader.head = 1
	reader.mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(response.String(), "id: 1") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stream did not stop after cancellation")
	}

	if !strings.Contains(response.String(), "id: 1") {
		t.Fatalf("fallback polling did not replay new journal entry: %s", response.String())
	}
}

func TestSyncEventStreamEmitsResyncWhenReplayIsIncomplete(t *testing.T) {
	reader := &streamJournalFake{events: []live.JournalEvent{validStreamEvent(2)}, head: 2}
	response := httptest.NewRecorder()
	router := streamRouter(
		reader,
		&streamHubFake{subscription: &live.WakeupSubscription{Events: make(chan uint64)}},
		func(*gin.Context) (string, error) {
			return "owner-1", nil
		},
		nil,
	)
	router.ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/sync/events/stream?workspaceId=workspace-1", nil),
	)

	if !strings.Contains(response.Body.String(), "event: resync") {
		t.Fatalf("incomplete replay did not request snapshot reload: %s", response.Body.String())
	}

	if strings.Contains(response.Body.String(), "id: 2") {
		t.Fatalf("incomplete history was emitted before resync: %s", response.Body.String())
	}
}

func TestSyncEventStreamResyncsWhenCursorIsAheadOfJournal(t *testing.T) {
	reader := &streamJournalFake{head: 1, err: live.ErrInvalidJournalEvent}
	response := httptest.NewRecorder()
	router := streamRouter(
		reader,
		&streamHubFake{subscription: &live.WakeupSubscription{Events: make(chan uint64)}},
		func(*gin.Context) (string, error) {
			return "owner-1", nil
		},
		nil,
	)
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/sync/events/stream?workspaceId=workspace-1&after=2",
		nil,
	))

	if !strings.Contains(response.Body.String(), "event: resync") {
		t.Fatalf("ahead cursor did not request snapshot reload: %s", response.Body.String())
	}
}

func TestSyncEventStreamCursorIsDecimalSequence(t *testing.T) {
	for _, raw := range []string{"0", "1", strconv.FormatUint(^uint64(0), 10)} {
		if _, err := parseSyncStreamCursor(raw, ""); err != nil {
			t.Errorf("valid cursor %q rejected: %v", raw, err)
		}
	}
}
