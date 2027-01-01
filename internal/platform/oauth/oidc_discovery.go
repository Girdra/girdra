package oauth

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

func (h *Handler) oidcMetadata(c *gin.Context) {
	issuer := h.oidcIssuer(c)
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/oauth/oidc/authorize",
		"token_endpoint":                        issuer + "/oauth/oidc/token",
		"userinfo_endpoint":                     issuer + "/oauth/oidc/userinfo",
		"revocation_endpoint":                   issuer + "/oauth/oidc/revoke",
		"jwks_uri":                              issuer + "/.well-known/jwks.json",
		oauthMetadataResponseTypes:              []string{oidcResponseTypeCode},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"EdDSA"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{oauthTokenAuthMethodNone},
		oauthMetadataScopes:                     oidcprovider.AllowedScopes(),
		"claims_supported":                      []string{"sub", "name", "email", "email_verified", "apps", "roles"},
	})
}

func (h *Handler) oidcJWKS(c *gin.Context) {
	keys, err := h.oidcProvider.JWKS(c.Request.Context())
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oidcUnavailable})

		return
	}

	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, keys)
}
