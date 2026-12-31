package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readyTimeout = 2 * time.Second

// readinessChecker reports whether the database answers.
type readinessChecker interface {
	Ready(ctx context.Context) error
}

type readyBody struct {
	Status string `json:"status"`
}

func ConfigureReadiness(h *Handler, checker readinessChecker) { h.readiness = checker }

// ConfigureHTTPMetrics installs the middleware that measures requests; without
// this call the router has none.
func ConfigureHTTPMetrics(h *Handler, middleware gin.HandlerFunc) { h.httpMetrics = middleware }

// ready answers 200 only when the database does. The cause of a failure is not
// in the response: this route is public.
func (h *Handler) ready(c *gin.Context) {
	c.Header("Cache-Control", cacheControlNoStore)

	ctx, cancel := context.WithTimeout(c.Request.Context(), readyTimeout)
	defer cancel()

	if h.readiness == nil || h.readiness.Ready(ctx) != nil {
		c.JSON(http.StatusServiceUnavailable, readyBody{"unavailable"})

		return
	}

	c.JSON(http.StatusOK, readyBody{"ready"})
}
