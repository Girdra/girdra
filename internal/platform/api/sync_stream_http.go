package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"girdra.dev/girdra/internal/live"
	"github.com/gin-gonic/gin"
)

// syncStreamPollInterval est une variable pour que les tests raccourcissent le repli par polling.
var syncStreamPollInterval = 1500 * time.Millisecond

const (
	syncStreamHeartbeatInterval = 25 * time.Second
	syncStreamPageSize          = 500
)

type syncStreamHub interface {
	Subscribe(ownerID, workspaceID string) *live.WakeupSubscription
}

// RegisterSyncEventStream adds the journal-backed SSE endpoint. onActive is
// called on connection and periodically so a snapshot worker can retain scope.
func RegisterSyncEventStream(
	group *gin.RouterGroup,
	reader syncJournalReader,
	hub syncStreamHub,
	owner func(*gin.Context) (string, error),
	onActive func(ownerID, workspaceID string),
) {
	group.GET("/sync/events/stream", func(c *gin.Context) {
		ownerID, err := owner(c)
		if err != nil || ownerID == "" {
			c.AbortWithStatus(http.StatusUnauthorized)

			return
		}

		workspaceID := c.Query("workspaceId")
		if workspaceID == "" {
			c.AbortWithStatus(http.StatusBadRequest)

			return
		}

		cursor, err := parseSyncStreamCursor(c.GetHeader("Last-Event-ID"), c.Query("after"))
		if err != nil {
			c.AbortWithStatus(http.StatusBadRequest)

			return
		}

		serveSyncEventStream(c, reader, hub, ownerID, workspaceID, cursor, onActive)
	})
}

func parseSyncStreamCursor(lastEventID, after string) (uint64, error) {
	raw := lastEventID
	if raw == "" {
		raw = after
	}

	if raw == "" {
		return 0, nil
	}

	return strconv.ParseUint(raw, 10, 64)
}

func serveSyncEventStream(
	c *gin.Context,
	reader syncJournalReader,
	hub syncStreamHub,
	ownerID, workspaceID string,
	cursor uint64,
	onActive func(string, string),
) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.AbortWithStatus(http.StatusInternalServerError)

		return
	}

	// Subscribe before reading the durable journal. A commit between these
	// operations is then either in catch-up or leaves a wakeup behind.
	subscription := hub.Subscribe(ownerID, workspaceID)
	defer subscription.Close()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Header("X-Content-Type-Options", "nosniff")

	if _, err := fmt.Fprint(c.Writer, ": connected\n\n"); err != nil {
		return
	}

	flusher.Flush()

	if onActive != nil {
		onActive(ownerID, workspaceID)
	}

	if replaySyncJournalOrResync(
		c.Request.Context(),
		c.Writer,
		flusher,
		reader,
		ownerID,
		workspaceID,
		&cursor,
	) {
		return
	}

	poll := time.NewTicker(syncStreamPollInterval)
	defer poll.Stop()

	heartbeat := time.NewTicker(syncStreamHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case _, open := <-subscription.Events:
			if !open {
				return
			}

			if replaySyncJournalOrResync(
				c.Request.Context(),
				c.Writer,
				flusher,
				reader,
				ownerID,
				workspaceID,
				&cursor,
			) {
				return
			}
		case <-poll.C:
			if onActive != nil {
				onActive(ownerID, workspaceID)
			}

			if replaySyncJournalOrResync(
				c.Request.Context(),
				c.Writer,
				flusher,
				reader,
				ownerID,
				workspaceID,
				&cursor,
			) {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
				return
			}

			flusher.Flush()
		}
	}
}

func replaySyncJournalOrResync(
	ctx context.Context,
	writer interface{ Write([]byte) (int, error) },
	flusher http.Flusher,
	reader syncJournalReader,
	ownerID, workspaceID string,
	cursor *uint64,
) bool {
	err := replaySyncJournal(ctx, writer, flusher, reader, ownerID, workspaceID, cursor)
	if errors.Is(err, live.ErrSyncCursorExpired) || errors.Is(err, live.ErrInvalidJournalEvent) {
		_ = writeSyncStreamResync(writer, flusher)
	}

	return err != nil
}

func replaySyncJournal(
	ctx context.Context,
	writer interface{ Write([]byte) (int, error) },
	flusher http.Flusher,
	reader syncJournalReader,
	ownerID, workspaceID string,
	cursor *uint64,
) error {
	for {
		events, head, err := reader.ReadAfter(ctx, ownerID, workspaceID, *cursor, syncStreamPageSize)
		if err != nil {
			return err
		}

		sort.SliceStable(events, func(i, j int) bool { return events[i].Seq < events[j].Seq })

		for _, event := range events {
			if event.Seq <= *cursor {
				continue
			}

			if event.Seq != *cursor+1 {
				return live.ErrSyncCursorExpired
			}

			if err := writeSyncStreamEvent(writer, flusher, event); err != nil {
				return err
			}

			*cursor = event.Seq
		}

		if *cursor >= head {
			return nil
		}

		if len(events) == 0 {
			return live.ErrSyncCursorExpired
		}
	}
}

type syncStreamEventBody struct {
	WorkspaceID      string    `json:"workspaceId"`
	Seq              uint64    `json:"seq"`
	Entity           string    `json:"entity"`
	EntityID         string    `json:"entityId"`
	Version          uint64    `json:"version"`
	Operation        string    `json:"op"`
	ClientMutationID string    `json:"clientMutationId,omitempty"`
	OccurredAt       time.Time `json:"occurredAt"`
}

func writeSyncStreamEvent(
	writer interface{ Write([]byte) (int, error) },
	flusher http.Flusher,
	event live.JournalEvent,
) error {
	body, err := json.Marshal(syncStreamEventBody{
		WorkspaceID: event.WorkspaceID,
		Seq:         event.Seq, Entity: event.Entity, EntityID: event.EntityID,
		Version: event.Version, Operation: event.Operation,
		ClientMutationID: event.ClientMutationID, OccurredAt: event.OccurredAt,
	})
	if err != nil {
		return err
	}

	if _, err := fmt.Fprintf(writer, "id: %d\nevent: journal\ndata: %s\n\n", event.Seq, body); err != nil {
		return err
	}

	flusher.Flush()

	return nil
}

func writeSyncStreamResync(writer interface{ Write([]byte) (int, error) }, flusher http.Flusher) error {
	if _, err := fmt.Fprint(writer, "event: resync\ndata: {\"full\":true}\n\n"); err != nil {
		return err
	}

	flusher.Flush()

	return nil
}
