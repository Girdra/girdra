package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/live"
)

func TestLiveEventsRequiresAuthenticatedOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterLiveEvents(router.Group("/api/v1"), live.NewHub(4, 2), func(*gin.Context) (string, error) {
		return "", errors.New("unauthenticated")
	})

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
