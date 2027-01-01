package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/live"
)

// RegisterLiveEvents installs the authenticated SSE endpoint on a group whose
// middleware has already established the user's session. The owner resolver
// must derive identity from that session, never from request parameters.
func RegisterLiveEvents(group *gin.RouterGroup, hub *live.Hub, owner func(*gin.Context) (string, error)) {
	group.GET("/events", func(c *gin.Context) {
		userID, err := owner(c)
		if err != nil || userID == "" {
			c.AbortWithStatus(http.StatusUnauthorized)

			return
		}

		serveLiveEvents(c, hub, userID)
	})
}

func serveLiveEvents(c *gin.Context, hub *live.Hub, userID string) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.AbortWithStatus(http.StatusInternalServerError)

		return
	}

	cursor := c.GetHeader("Last-Event-ID")
	if cursor == "" {
		cursor = c.Query("lastEventId")
	}

	subscription, replay, resync := hub.SubscribeFrom(userID, cursor)
	defer subscription.Close()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	if _, err := fmt.Fprint(c.Writer, ": connected\n\n"); err != nil {
		return
	}

	flusher.Flush()

	if resync {
		if err := writeLiveResync(c.Writer, flusher); err != nil {
			return
		}
	} else {
		for _, event := range replay {
			if err := writeLiveEvent(c.Writer, flusher, event); err != nil {
				return
			}
		}
	}

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case event, ok := <-subscription.Events:
			if !ok {
				return
			}

			if err := writeLiveEvent(c.Writer, flusher, event); err != nil {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
				return
			}

			flusher.Flush()
		}
	}
}

func writeLiveEvent(writer io.Writer, flusher http.Flusher, event live.Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(writer, "id: %s\nevent: invalidate\ndata: %s\n\n", event.ID, data)
	if err == nil {
		flusher.Flush()
	}

	return err
}

func writeLiveResync(writer io.Writer, flusher http.Flusher) error {
	if _, err := fmt.Fprint(writer, "event: resync\ndata: {\"full\":true}\n\n"); err != nil {
		return err
	}

	flusher.Flush()

	return nil
}
