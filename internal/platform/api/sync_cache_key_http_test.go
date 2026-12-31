package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSyncCacheKeyIsSessionScopedAndNotCacheable(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	RegisterSyncCacheKey(
		router.Group("/api/v1"),
		func() string { return "0123456789abcdef0123456789abcdef" },
		func(*gin.Context) (string, error) { return "owner-a", nil },
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/sync/cache-key?ownerId=owner-b", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK ||
		response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Pragma") != "no-cache" ||
		response.Header().Get("Vary") != "Authorization" {
		t.Fatalf("response = %d %v", response.Code, response.Header())
	}

	var got syncCacheKeyResponse
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode cache key: %v", err)
	}

	key, err := base64.RawURLEncoding.DecodeString(got.Key)
	if err != nil {
		t.Fatalf("decode returned key: %v", err)
	}

	if len(key) != 32 || got.KeyID == "" || got.Algorithm != syncCacheKeyAlgorithm {
		t.Fatalf("invalid key response: %#v", got)
	}

	otherOwnerKey, otherOwnerID := deriveSyncCacheKey(
		"0123456789abcdef0123456789abcdef",
		"owner-b",
	)

	rotatedKey, rotatedID := deriveSyncCacheKey(
		"fedcba9876543210fedcba9876543210",
		"owner-a",
	)
	if got.Key == base64.RawURLEncoding.EncodeToString(otherOwnerKey) ||
		got.KeyID == otherOwnerID ||
		got.Key == base64.RawURLEncoding.EncodeToString(rotatedKey) ||
		got.KeyID == rotatedID {
		t.Fatal("cache keys must differ by owner and server secret")
	}
}

func TestSyncCacheKeyRejectsMissingSessionOrServerSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("unauthorized", func(t *testing.T) {
		router := gin.New()
		RegisterSyncCacheKey(
			router.Group("/api/v1"),
			func() string { return "0123456789abcdef0123456789abcdef" },
			func(*gin.Context) (string, error) { return "", errors.New("no session") },
		)

		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sync/cache-key", nil))

		if response.Code != http.StatusUnauthorized ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unauthorized response = %d %v", response.Code, response.Header())
		}
	})

	t.Run("server secret missing", func(t *testing.T) {
		router := gin.New()
		RegisterSyncCacheKey(
			router.Group("/api/v1"),
			func() string { return "short" },
			func(*gin.Context) (string, error) { return "owner-a", nil },
		)

		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/sync/cache-key", nil))

		if response.Code != http.StatusServiceUnavailable ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("missing-secret response = %d %v", response.Code, response.Header())
		}
	})
}
