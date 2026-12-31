package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type healthBody struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
}

// health also gives the short commit SHA of the build: the deployment and the interface
// use it to check which version runs.
func health(version string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", cacheControlNoStore)
		c.JSON(http.StatusOK, healthBody{"ok", "girdra-api", version, time.Now().UTC()})
	}
}
