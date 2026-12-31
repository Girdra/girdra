package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"girdra.dev/girdra/internal/securityaudit"
	"github.com/gin-gonic/gin"
)

func (h *Handler) listSecurityAudit(c *gin.Context) {
	if h.securityAudit == nil {
		c.AbortWithStatusJSON(
			http.StatusServiceUnavailable,
			gin.H{keyDetail: "Le journal d'audit n'est pas configuré."},
		)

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
			c.AbortWithStatusJSON(
				http.StatusBadRequest,
				gin.H{keyDetail: "Le nombre d'événements doit être compris entre 1 et 100."},
			)

			return
		}

		filter.Limit = limit
	}

	for key, target := range map[string]**time.Time{"from": &filter.From, "to": &filter.To} {
		if value := c.Query(key); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				c.AbortWithStatusJSON(
					http.StatusBadRequest,
					gin.H{keyDetail: "Les dates doivent suivre le format RFC 3339."},
				)

				return
			}

			*target = &parsed
		}
	}

	events, err := h.securityAudit.List(c.Request.Context(), fmt.Sprint(owner), filter)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyDetail: "Le filtre du journal d'audit est invalide."})

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"events": events})
}
