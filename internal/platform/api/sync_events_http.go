package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

type syncJournalReader interface {
	ReadAfter(
		ctx context.Context,
		ownerID, workspaceID string,
		seq uint64,
		limit int64,
	) ([]live.JournalEvent, uint64, error)
}

type syncEventsResponse struct {
	Events  []live.JournalEvent `json:"events"`
	HeadSeq uint64              `json:"headSeq"`
}

// ConfigureSyncJournal enables the authenticated journal replay endpoint.
func ConfigureSyncJournal(h *Handler, reader syncJournalReader) {
	h.syncJournal = reader
}

// ConfigureSyncEventStream enables the live journal wakeup endpoint.
func ConfigureSyncEventStream(h *Handler, hub *live.WakeupHub) {
	h.syncWakeupHub = hub
}

// RegisterSyncEvents exposes the durable journal through the authenticated
// user scope. The caller never controls owner identity in query parameters.
func RegisterSyncEvents(
	group *gin.RouterGroup,
	reader syncJournalReader,
	owner func(*gin.Context) (string, error),
) {
	group.GET("/sync/events", func(c *gin.Context) {
		ownerID, err := owner(c)
		if err != nil || ownerID == "" {
			c.AbortWithStatus(http.StatusUnauthorized)

			return
		}

		workspaceID := c.Query("workspaceId")
		if workspaceID == "" {
			httpproblem.Abort(c, http.StatusBadRequest, message.SpaceRequired)

			return
		}

		after := uint64(0)
		if raw := c.Query("after"); raw != "" {
			after, err = strconv.ParseUint(raw, 10, 64)
			if err != nil {
				httpproblem.Abort(c, http.StatusBadRequest, message.SyncCursorInvalid)

				return
			}
		}

		limit := int64(200)

		if raw := c.Query("limit"); raw != "" {
			value, parseErr := strconv.ParseInt(raw, 10, 64)
			if parseErr != nil || value < 1 || value > 500 {
				httpproblem.Abort(c, http.StatusBadRequest, message.SyncLimitInvalid)

				return
			}

			limit = value
		}

		events, head, readErr := reader.ReadAfter(c.Request.Context(), ownerID, workspaceID, after, limit)
		c.Header("Cache-Control", "no-store")

		switch {
		case errors.Is(readErr, live.ErrSyncCursorExpired):
			httpproblem.Abort(c, http.StatusGone, message.SyncCursorExpired)
		case errors.Is(readErr, live.ErrInvalidJournalEvent):
			httpproblem.Abort(c, http.StatusBadRequest, message.SyncCursorInvalid)
		case readErr != nil:
			httpproblem.Abort(c, http.StatusInternalServerError, message.SyncUnreadable)
		default:
			c.JSON(http.StatusOK, syncEventsResponse{Events: events, HeadSeq: head})
		}
	})
}
