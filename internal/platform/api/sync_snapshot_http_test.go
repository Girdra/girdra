package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/productivity"
)

type snapshotCursorFake struct {
	cursor         uint64
	calls          atomic.Int32
	reconcileCalls atomic.Int32
	entered        chan struct{}
	release        chan struct{}
}

func (fake *snapshotCursorFake) Cursor(ctx context.Context, _, _ string) (uint64, error) {
	fake.calls.Add(1)

	if fake.entered != nil {
		select {
		case fake.entered <- struct{}{}:
		default:
		}
	}

	if fake.release != nil {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-fake.release:
		}
	}

	return fake.cursor, nil
}

func (fake *snapshotCursorFake) ReconcileWorkspace(
	context.Context,
	string,
	string,
	time.Time,
) ([]string, error) {
	fake.reconcileCalls.Add(1)

	return nil, nil
}

type snapshotOrganizationFake struct {
	lists     []productivity.OrganizationList
	items     map[string][]productivity.Item
	listCalls atomic.Int32
	itemCalls atomic.Int32
	err       error
}

func (fake *snapshotOrganizationFake) ListLists(
	_ context.Context,
	_ string,
	_ productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	fake.listCalls.Add(1)

	if fake.err != nil {
		return nil, fake.err
	}

	return fake.lists, nil
}

func (fake *snapshotOrganizationFake) ListItems(
	_ context.Context,
	_, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	fake.itemCalls.Add(1)

	if fake.err != nil {
		return nil, fake.err
	}

	return fake.items[listID], nil
}

func snapshotRouter(
	refresher *SyncSnapshotRefresher,
	owner func(*gin.Context) (string, error),
) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterSyncSnapshot(router.Group("/api/v1"), refresher, owner)

	return router
}

func TestSyncSnapshotCacheMissDoesNotReadDatabase(t *testing.T) {
	cursor := &snapshotCursorFake{cursor: 17}
	organization := &snapshotOrganizationFake{}
	refresher := newSyncSnapshotRefresher(cursor, organization)
	router := snapshotRouter(refresher, func(*gin.Context) (string, error) {
		return "owner-a", nil
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot?workspaceId=space-1", nil),
	)

	if response.Code != http.StatusServiceUnavailable ||
		response.Header().Get("Retry-After") != "1" ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("miss response status %d headers %v", response.Code, response.Header())
	}

	if cursor.calls.Load() != 0 || organization.listCalls.Load() != 0 || organization.itemCalls.Load() != 0 {
		t.Fatalf(
			"GET performed reads: cursor=%d lists=%d items=%d",
			cursor.calls.Load(), organization.listCalls.Load(), organization.itemCalls.Load(),
		)
	}
}

func TestSyncSnapshotETagAndCacheHitDoNotReadDatabase(t *testing.T) {
	cursor := &snapshotCursorFake{cursor: 17}
	organization := &snapshotOrganizationFake{
		lists: []productivity.OrganizationList{
			{ID: "list-in-scope", SpaceID: "space-1"},
			{ID: "list-out-of-scope", SpaceID: "space-2"},
		},
		items: map[string][]productivity.Item{
			"list-in-scope": {
				{ID: "item-1", ListID: "list-in-scope", Title: "Canonical", Description: "private long description"},
			},
			"list-out-of-scope": {{ID: "item-2", ListID: "list-out-of-scope", Title: "Outside"}},
		},
	}

	refresher := newSyncSnapshotRefresher(cursor, organization)
	if err := refresher.refreshScope(context.Background(), syncSnapshotKey{"owner-a", "space-1"}); err != nil {
		t.Fatal(err)
	}

	if cursor.reconcileCalls.Load() != 1 {
		t.Fatalf("reconcile calls = %d, want one", cursor.reconcileCalls.Load())
	}

	router := snapshotRouter(refresher, func(*gin.Context) (string, error) {
		return "owner-a", nil
	})

	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot?workspaceId=space-1&ownerId=evil", nil)
	firstRequest.Header.Set("Accept-Encoding", "gzip")
	router.ServeHTTP(first, firstRequest)

	if first.Code != http.StatusOK || first.Header().Get("ETag") != `"17"` ||
		first.Header().Get("Cache-Control") != "no-store" ||
		first.Header().Get("Content-Encoding") != "gzip" ||
		first.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("first response status %d headers %v", first.Code, first.Header())
	}

	reader, err := gzip.NewReader(bytes.NewReader(first.Body.Bytes()))
	if err != nil {
		t.Fatalf("read gzip response: %v", err)
	}

	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("decompress snapshot: %v", err)
	}

	if err := reader.Close(); err != nil {
		t.Fatalf("close gzip reader: %v", err)
	}

	var dto struct {
		Cursor uint64                 `json:"cursor"`
		Items  []organizationItemBody `json:"items"`
	}
	if err := json.Unmarshal(decoded, &dto); err != nil {
		t.Fatalf("decode snapshot DTO: %v", err)
	}

	if dto.Cursor != 17 || len(dto.Items) != 1 || dto.Items[0].ID != "item-1" ||
		dto.Items[0].Description != "" || strings.Contains(string(decoded), "private long description") {
		t.Fatalf("decoded snapshot DTO = %+v", dto)
	}

	conditional := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot?workspaceId=space-1", nil)
	request.Header.Set("If-None-Match", `"17"`)
	request.Header.Set("Accept-Encoding", "gzip")
	router.ServeHTTP(conditional, request)

	if conditional.Code != http.StatusNotModified || conditional.Body.Len() != 0 ||
		conditional.Header().Get("Cache-Control") != "no-store" ||
		conditional.Header().Get("Content-Encoding") != "gzip" ||
		conditional.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf(
			"conditional response status %d headers %v body %q",
			conditional.Code,
			conditional.Header(),
			conditional.Body.String(),
		)
	}

	if cursor.calls.Load() != 1 || organization.listCalls.Load() != 1 || organization.itemCalls.Load() != 1 {
		t.Fatalf(
			"GET refreshed cache: cursor=%d lists=%d items=%d",
			cursor.calls.Load(),
			organization.listCalls.Load(),
			organization.itemCalls.Load(),
		)
	}
}

func TestSyncSnapshotCacheIsOwnerIsolated(t *testing.T) {
	cursor := &snapshotCursorFake{cursor: 5}
	organization := &snapshotOrganizationFake{lists: []productivity.OrganizationList{}}

	refresher := newSyncSnapshotRefresher(cursor, organization)
	for _, owner := range []string{"owner-a", "owner-b"} {
		if err := refresher.refreshScope(context.Background(), syncSnapshotKey{owner, "space-1"}); err != nil {
			t.Fatal(err)
		}
	}

	ownerID := "owner-a"
	router := snapshotRouter(refresher, func(*gin.Context) (string, error) { return ownerID, nil })

	doRequest := func() int {
		response := httptest.NewRecorder()
		router.ServeHTTP(
			response,
			httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot?workspaceId=space-1", nil),
		)

		return response.Code
	}
	if status := doRequest(); status != http.StatusOK {
		t.Fatalf("first owner status = %d", status)
	}

	ownerID = "owner-b"

	if status := doRequest(); status != http.StatusOK {
		t.Fatalf("second owner status = %d", status)
	}

	if cursor.calls.Load() != 2 {
		t.Fatalf("GET caused additional cursor reads: %d", cursor.calls.Load())
	}
}

func TestSyncSnapshotRequiresWorkspaceAndOwner(t *testing.T) {
	t.Run("workspace required", func(t *testing.T) {
		cursor := &snapshotCursorFake{}
		refresher := newSyncSnapshotRefresher(cursor, &snapshotOrganizationFake{})
		router := snapshotRouter(refresher, func(*gin.Context) (string, error) { return "owner-a", nil })
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot", nil))

		if response.Code != http.StatusBadRequest || cursor.calls.Load() != 0 {
			t.Fatalf("status = %d cursor calls = %d", response.Code, cursor.calls.Load())
		}
	})
	t.Run("unauthorized", func(t *testing.T) {
		cursor := &snapshotCursorFake{}
		refresher := newSyncSnapshotRefresher(cursor, &snapshotOrganizationFake{})
		router := snapshotRouter(refresher, func(*gin.Context) (string, error) { return "", errors.New("no session") })
		response := httptest.NewRecorder()
		router.ServeHTTP(
			response,
			httptest.NewRequest(http.MethodGet, "/api/v1/sync/snapshot?workspaceId=space-1", nil),
		)

		if response.Code != http.StatusUnauthorized || cursor.calls.Load() != 0 {
			t.Fatalf("status = %d cursor calls = %d", response.Code, cursor.calls.Load())
		}
	})
}

func TestSyncSnapshotConcurrentRefreshesCoalesce(t *testing.T) {
	cursor := &snapshotCursorFake{
		cursor: 9, entered: make(chan struct{}, 1), release: make(chan struct{}),
	}
	organization := &snapshotOrganizationFake{lists: []productivity.OrganizationList{}}
	refresher := newSyncSnapshotRefresher(cursor, organization)
	key := syncSnapshotKey{"owner-a", "space-1"}

	firstDone := make(chan error, 1)
	go func() { firstDone <- refresher.refreshScope(context.Background(), key) }()

	<-cursor.entered

	const waiters = 8

	var waitGroup sync.WaitGroup
	waitGroup.Add(waiters)

	for range waiters {
		go func() {
			defer waitGroup.Done()

			if err := refresher.refreshScope(context.Background(), key); err != nil {
				t.Errorf("coalesced refresh failed: %v", err)
			}
		}()
	}

	waitFor(t, time.Second, func() bool {
		refresher.mu.Lock()
		defer refresher.mu.Unlock()

		return refresher.inFlight[key].waiters == waiters
	})
	close(cursor.release)
	waitGroup.Wait()

	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}

	if got := cursor.calls.Load(); got != 1 {
		t.Fatalf("cursor calls = %d, want one coalesced rebuild", got)
	}
}

func TestSyncSnapshotBackgroundRefreshesActiveScopesPeriodically(t *testing.T) {
	cursor := &snapshotCursorFake{cursor: 11}
	organization := &snapshotOrganizationFake{lists: []productivity.OrganizationList{}}
	refresher := newSyncSnapshotRefresher(cursor, organization)
	refresher.interval = 10 * time.Millisecond

	_, ok := refresher.request("owner-a", "space-1")
	if ok {
		t.Fatal("new scope unexpectedly had a snapshot")
	}

	ctx, cancel := context.WithCancel(context.Background())
	go refresher.run(ctx)

	defer func() {
		cancel()
		<-refresher.done
	}()

	waitFor(t, time.Second, func() bool {
		return cursor.calls.Load() >= 2 && organization.listCalls.Load() >= 2
	})

	if got := cursor.calls.Load(); got < 2 {
		t.Fatalf("periodic refreshes = %d, want initial and periodic refresh", got)
	}

	if got := organization.listCalls.Load(); got < 2 {
		t.Fatalf("snapshot reads = %d, want periodic rebuild", got)
	}
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("condition was not met before timeout")
}
