package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"

	"girdra.dev/girdra/internal/platform/httpproblem"
	"github.com/gin-gonic/gin"
)

const (
	syncCacheKeyAlgorithm = "HKDF-SHA-256/AES-GCM-256"
	syncCacheKeyDomain    = "girdra.sync-cache-key.v1\x00"
)

type syncCacheKeyResponse struct {
	Key       string `json:"key"`
	KeyID     string `json:"keyId"`
	Algorithm string `json:"algorithm"`
}

// RegisterSyncCacheKey returns a user-scoped root key for client-side HKDF.
// The root key is derived from a server-only secret and is never persisted.
func RegisterSyncCacheKey(
	group *gin.RouterGroup,
	sessionSecret func() string,
	owner func(*gin.Context) (string, error),
) {
	group.GET("/sync/cache-key", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Pragma", "no-cache")
		c.Header("Vary", "Authorization")

		ownerID, err := owner(c)
		if err != nil || ownerID == "" {
			c.AbortWithStatus(http.StatusUnauthorized)

			return
		}

		secret := sessionSecret()
		if len(secret) < 32 {
			httpproblem.Abort(
				c,
				http.StatusServiceUnavailable,
				"Clé de cache indisponible",
				"La clé de cache de synchronisation n’est pas configurée.",
			)

			return
		}

		key, keyID := deriveSyncCacheKey(secret, ownerID)
		c.JSON(http.StatusOK, syncCacheKeyResponse{
			Key:       base64.RawURLEncoding.EncodeToString(key),
			KeyID:     keyID,
			Algorithm: syncCacheKeyAlgorithm,
		})
	})
}

func deriveSyncCacheKey(sessionSecret, ownerID string) ([]byte, string) {
	mac := hmac.New(sha256.New, []byte(sessionSecret))
	_, _ = mac.Write([]byte(syncCacheKeyDomain))
	_, _ = mac.Write([]byte(ownerID))
	key := mac.Sum(nil)

	keyIDMAC := hmac.New(sha256.New, key)
	_, _ = keyIDMAC.Write([]byte("girdra.sync-cache-key-id.v1"))
	keyID := base64.RawURLEncoding.EncodeToString(keyIDMAC.Sum(nil)[:12])

	return key, keyID
}
