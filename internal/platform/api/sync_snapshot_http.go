package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"girdra.dev/girdra/internal/platform/httpproblem"
	"girdra.dev/girdra/internal/productivity"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const (
	syncSnapshotTTL        = 60 * time.Second
	syncSnapshotScopeLease = 2 * syncSnapshotTTL
)

type syncSnapshotCursor interface {
	Cursor(context.Context, string, string) (uint64, error)
	ReconcileWorkspace(context.Context, string, string, time.Time) ([]string, error)
}

type syncSnapshotReader interface {
	ListLists(context.Context, string, productivity.OrganizationFilter) ([]productivity.OrganizationList, error)
	ListItems(context.Context, string, string, productivity.OrganizationFilter) ([]productivity.Item, error)
}

type syncSnapshot struct {
	WorkspaceID string                 `json:"workspaceId"`
	Cursor      uint64                 `json:"cursor"`
	Items       []organizationItemBody `json:"items"`
}

type syncSnapshotEntry struct {
	body []byte
	etag string
}

type syncSnapshotKey struct {
	ownerID     string
	workspaceID string
}

type syncSnapshotFlight struct {
	done    chan struct{}
	waiters int
}

// syncSnapshotRefresher serves snapshots from memory and rebuilds active
// owner/workspace scopes in a background worker.
type SyncSnapshotRefresher struct {
	mu           sync.Mutex
	entries      map[syncSnapshotKey]syncSnapshotEntry
	scopes       map[syncSnapshotKey]time.Time
	inFlight     map[syncSnapshotKey]*syncSnapshotFlight
	journal      syncSnapshotCursor
	organization syncSnapshotReader
	logger       *zap.Logger
	now          func() time.Time
	interval     time.Duration
	wake         chan struct{}
	stop         context.CancelFunc
	done         chan struct{}
}

func newSyncSnapshotRefresher(
	journal syncSnapshotCursor,
	organization syncSnapshotReader,
) *SyncSnapshotRefresher {
	return &SyncSnapshotRefresher{
		entries:  make(map[syncSnapshotKey]syncSnapshotEntry),
		scopes:   make(map[syncSnapshotKey]time.Time),
		inFlight: make(map[syncSnapshotKey]*syncSnapshotFlight),
		journal:  journal, organization: organization,
		logger: zap.NewNop(),
		now:    time.Now, interval: syncSnapshotTTL,
		wake: make(chan struct{}, 1), done: make(chan struct{}),
	}
}

// NewSyncSnapshotRefresher wires the refresh worker into the Fx lifecycle.
func NewSyncSnapshotRefresher(
	lifecycle fx.Lifecycle,
	journal syncSnapshotCursor,
	organization syncSnapshotReader,
	logger *zap.Logger,
) *SyncSnapshotRefresher {
	refresher := newSyncSnapshotRefresher(journal, organization)
	if logger != nil {
		refresher.logger = logger
	}

	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, cancel := context.WithCancel(context.Background())

			refresher.mu.Lock()
			refresher.stop = cancel

			refresher.mu.Unlock()
			go refresher.run(ctx)

			return nil
		},
		OnStop: func(context.Context) error {
			refresher.mu.Lock()
			stop := refresher.stop
			refresher.mu.Unlock()

			if stop != nil {
				stop()
				<-refresher.done
			}

			return nil
		},
	})

	return refresher
}

func ConfigureSyncSnapshot(h *Handler, refresher *SyncSnapshotRefresher) {
	h.syncSnapshot = refresher
}

func RegisterSyncSnapshot(
	group *gin.RouterGroup,
	refresher *SyncSnapshotRefresher,
	owner func(*gin.Context) (string, error),
) {
	group.GET("/sync/snapshot", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")

		ownerID, err := owner(c)
		if err != nil || ownerID == "" {
			c.AbortWithStatus(http.StatusUnauthorized)

			return
		}

		workspaceID := c.Query("workspaceId")
		if workspaceID == "" {
			httpproblem.Abort(c, http.StatusBadRequest, "Paramètre invalide", "workspaceId est requis.")

			return
		}

		entry, ok := refresher.request(ownerID, workspaceID)
		if !ok {
			c.Header("Retry-After", "1")
			httpproblem.Abort(
				c,
				http.StatusServiceUnavailable,
				"Instantané temporairement indisponible",
				"L’instantané est en cours de préparation ; réessayez dans un instant.",
			)

			return
		}

		compressed := acceptsGzip(c.GetHeader("Accept-Encoding"))
		c.Header("Vary", "Accept-Encoding")

		if compressed {
			c.Header("Content-Encoding", "gzip")
		}

		c.Header("ETag", `"`+entry.etag+`"`)

		if etagMatches(c.GetHeader("If-None-Match"), entry.etag) {
			c.Status(http.StatusNotModified)

			return
		}

		body := entry.body
		if !compressed {
			reader, gzipErr := gzip.NewReader(bytes.NewReader(entry.body))
			if gzipErr != nil {
				httpproblem.Abort(
					c,
					http.StatusInternalServerError,
					"Erreur interne",
					"Impossible de lire l’instantané compressé.",
				)

				return
			}

			body, gzipErr = io.ReadAll(reader)

			closeErr := reader.Close()
			if gzipErr != nil || closeErr != nil {
				httpproblem.Abort(
					c,
					http.StatusInternalServerError,
					"Erreur interne",
					"Impossible de lire l’instantané compressé.",
				)

				return
			}
		}

		c.Data(http.StatusOK, "application/json; charset=utf-8", body)
	})
}

func (refresher *SyncSnapshotRefresher) request(ownerID, workspaceID string) (syncSnapshotEntry, bool) {
	key := syncSnapshotKey{ownerID: ownerID, workspaceID: workspaceID}

	refresher.mu.Lock()
	defer refresher.mu.Unlock()

	refresher.touchLocked(key)

	entry, ok := refresher.entries[key]
	if !ok {
		return syncSnapshotEntry{}, false
	}

	entry.body = append([]byte(nil), entry.body...)

	return entry, true
}

func (refresher *SyncSnapshotRefresher) touch(ownerID, workspaceID string) {
	key := syncSnapshotKey{ownerID: ownerID, workspaceID: workspaceID}

	refresher.mu.Lock()
	defer refresher.mu.Unlock()

	refresher.touchLocked(key)
}

func (refresher *SyncSnapshotRefresher) touchLocked(key syncSnapshotKey) {
	refresher.scopes[key] = refresher.now()

	if _, ok := refresher.entries[key]; !ok {
		select {
		case refresher.wake <- struct{}{}:
		default:
		}
	}
}

func (refresher *SyncSnapshotRefresher) run(ctx context.Context) {
	defer close(refresher.done)

	ticker := time.NewTicker(refresher.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-refresher.wake:
		case <-ticker.C:
		}

		refresher.refreshActive(ctx)
	}
}

func (refresher *SyncSnapshotRefresher) refreshActive(ctx context.Context) {
	now := refresher.now()
	refresher.mu.Lock()

	active := make([]syncSnapshotKey, 0, len(refresher.scopes))
	for key, lastSeen := range refresher.scopes {
		if now.Sub(lastSeen) > syncSnapshotScopeLease {
			delete(refresher.scopes, key)
			delete(refresher.entries, key)

			continue
		}

		active = append(active, key)
	}
	refresher.mu.Unlock()

	for _, key := range active {
		if err := refresher.refreshScope(ctx, key); err != nil && ctx.Err() != nil {
			return
		}
	}
}

func (refresher *SyncSnapshotRefresher) refreshScope(ctx context.Context, key syncSnapshotKey) error {
	refresher.mu.Lock()
	if pending, ok := refresher.inFlight[key]; ok {
		pending.waiters++
		refresher.mu.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-pending.done:
			return nil
		}
	}

	pending := &syncSnapshotFlight{done: make(chan struct{})}
	refresher.inFlight[key] = pending
	refresher.mu.Unlock()

	entry, err := refresher.build(ctx, key)
	refresher.mu.Lock()
	if err == nil {
		refresher.entries[key] = entry
	}

	delete(refresher.inFlight, key)
	close(pending.done)
	refresher.mu.Unlock()

	return err
}

func (refresher *SyncSnapshotRefresher) build(ctx context.Context, key syncSnapshotKey) (syncSnapshotEntry, error) {
	cursor, err := refresher.journal.Cursor(ctx, key.ownerID, key.workspaceID)
	if err != nil {
		return syncSnapshotEntry{}, err
	}

	snapshot, err := readSyncSnapshot(ctx, refresher.organization, key.ownerID, key.workspaceID, cursor)
	if err != nil {
		return syncSnapshotEntry{}, err
	}

	reconciled, err := refresher.journal.ReconcileWorkspace(
		ctx, key.ownerID, key.workspaceID, refresher.now().Add(-time.Hour),
	)
	if err != nil {
		return syncSnapshotEntry{}, err
	}

	if len(reconciled) > 0 {
		refresher.logger.Warn(
			"sync snapshot reconciled organization item writes without journal events",
			zap.String("workspace_id", key.workspaceID),
			zap.Int("item_count", len(reconciled)),
		)
	}

	body, err := json.Marshal(snapshot)
	if err != nil {
		return syncSnapshotEntry{}, err
	}

	var compressed bytes.Buffer

	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(body); err != nil {
		return syncSnapshotEntry{}, err
	}

	if err := writer.Close(); err != nil {
		return syncSnapshotEntry{}, err
	}

	return syncSnapshotEntry{body: compressed.Bytes(), etag: strconv.FormatUint(cursor, 10)}, nil
}

func acceptsGzip(header string) bool {
	if strings.TrimSpace(header) == "" {
		return true
	}

	var (
		wildcardQuality *float64
		gzipQuality     *float64
	)

	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(strings.TrimSpace(item), ";")
		coding := strings.ToLower(strings.TrimSpace(parts[0]))
		quality := 1.0

		for _, parameter := range parts[1:] {
			name, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
				continue
			}

			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed < 0 || parsed > 1 {
				quality = 0
			} else {
				quality = parsed
			}
		}

		switch coding {
		case "gzip":
			gzipQuality = &quality
		case "*":
			wildcardQuality = &quality
		}
	}

	if gzipQuality != nil {
		return *gzipQuality > 0
	}

	return wildcardQuality != nil && *wildcardQuality > 0
}

func readSyncSnapshot(
	ctx context.Context,
	organization syncSnapshotReader,
	ownerID, workspaceID string,
	cursor uint64,
) (syncSnapshot, error) {
	lists, err := organization.ListLists(ctx, ownerID, productivity.OrganizationFilter{Archived: boolPointer(false)})
	if err != nil {
		return syncSnapshot{}, err
	}

	snapshot := syncSnapshot{WorkspaceID: workspaceID, Cursor: cursor, Items: []organizationItemBody{}}
	for _, list := range lists {
		if list.SpaceID != workspaceID {
			continue
		}

		items, listErr := organization.ListItems(ctx, ownerID, list.ID, productivity.OrganizationFilter{
			Archived: boolPointer(false),
		})
		if listErr != nil {
			return syncSnapshot{}, listErr
		}

		for _, item := range items {
			dto := organizationItemBodyOf(item)
			dto.Description = ""
			snapshot.Items = append(snapshot.Items, dto)
		}
	}

	return snapshot, nil
}

func etagMatches(header, cursor string) bool {
	for _, candidate := range splitETags(header) {
		if candidate == "*" || candidate == `"`+cursor+`"` || candidate == `W/"`+cursor+`"` {
			return true
		}
	}

	return false
}

func splitETags(header string) []string {
	if header == "" {
		return nil
	}

	parts := make([]string, 0, 1)
	start := 0

	for index, char := range header {
		if char == ',' {
			parts = append(parts, strings.TrimSpace(header[start:index]))
			start = index + 1
		}
	}

	return append(parts, strings.TrimSpace(header[start:]))
}
