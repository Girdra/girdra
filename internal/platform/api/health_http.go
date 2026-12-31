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

// health expose aussi le SHA court du build : le déploiement et l'interface
// s'en servent pour vérifier la version réellement en service.
func health(version string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", cacheControlNoStore)
		c.JSON(http.StatusOK, healthBody{"ok", "girdra-api", version, time.Now().UTC()})
	}
}
