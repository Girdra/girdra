package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/securityaudit"
)

func (h *Handler) listSecurityAudit(c *gin.Context) {
	if h.securityAudit == nil {
		httpproblem.Abort(c, http.StatusServiceUnavailable, message.AuditNotConfigured)

		return
	}

	owner, ok := c.Get("user_email")
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)

		return
	}

	filter := securityaudit.Filter{Action: c.Query("action"), Limit: 50}
	if value := c.Query("limit"); value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			httpproblem.Abort(c, http.StatusBadRequest, message.AuditLimitInvalid)

			return
		}

		filter.Limit = limit
	}

	for key, target := range map[string]**time.Time{"from": &filter.From, "to": &filter.To} {
		if value := c.Query(key); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				httpproblem.Abort(c, http.StatusBadRequest, message.AuditDateInvalid)

				return
			}

			*target = &parsed
		}
	}

	events, err := h.securityAudit.List(c.Request.Context(), fmt.Sprint(owner), filter)
	if err != nil {
		httpproblem.Abort(c, http.StatusBadRequest, message.AuditFilterInvalid)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"events": events})
}
