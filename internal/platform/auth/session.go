package auth

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"girdra.dev/girdra/internal/settings"
	"github.com/gin-gonic/gin"
)

const (
	loginPath = "/connexion"

	// Error codes read by the sign-in page.
	errorNotInvited      = "non-invite"
	errorOIDCUnavailable = "oidc-indisponible"
	errorUnverifiedEmail = "email-non-verifie"
)

// loginPage is the sign-in page that comes back to returnTo afterwards.
func loginPage(returnTo, errorCode string) string {
	query := url.Values{}
	if returnTo != "" {
		query.Set("returnTo", returnTo)
	}

	if errorCode != "" {
		query.Set("erreur", errorCode)
	}

	if len(query) == 0 {
		return loginPath
	}

	return loginPath + "?" + query.Encode()
}

// recordOwner is best effort: the profile of the owner is a convenience for
// the members.
func (m *Manager) recordOwner(c *gin.Context, runtime *Runtime, name, picture string) {
	if m.members != nil {
		_ = m.members.RecordOwner(
			c.Request.Context(), runtime.settings.AllowedGoogleEmail, name, picture,
		)
	}
}

// openSession starts the browser session of an authenticated and admitted
// person, and warns them when the device is new. It answers the request itself
// when it returns false.
func (m *Manager) openSession(c *gin.Context, runtime *Runtime, email, name, picture string) bool {
	sessions, ok := m.refreshRepository.(SessionRepository)
	if !ok {
		serverError(c, errors.New("session management repository is not configured"))

		return false
	}

	deviceID, err := c.Cookie(runtime.cookieName(deviceCookie))
	if err != nil || !validDeviceID(deviceID) {
		deviceID, err = randomToken()
		if err != nil {
			serverError(c, err)

			return false
		}

		m.setDeviceCookie(c, deviceID, int(deviceCookieTTL.Seconds()))
	}

	now := time.Now().UTC()
	metadata := sessionMetadata(c, runtime.settings.SessionSecret, deviceID, runtime.production)
	metadata.AuthenticatedAt = now

	knownDevice, err := sessions.KnownDevice(c.Request.Context(), email, metadata.DeviceKey)
	if err != nil {
		serverError(c, err)

		return false
	}

	var refresh string
	if knownDevice {
		refresh, err = m.issueRefreshTokenWithMetadata(
			c.Request.Context(), email, name, picture, "", now, now.Add(refreshTokenTTL), nil, metadata,
		)
	} else {
		refresh, err = m.issueNewDeviceRefresh(c.Request.Context(), email, name, picture, metadata, now)
	}

	if err != nil {
		serverError(c, err)

		return false
	}

	m.setRefreshCookie(c, refresh, int(refreshTokenTTL.Seconds()))

	return true
}

// returnDestination opens the short authorization session that returnTo needs
// and returns the address to go to. MCP authorizations stay owner-only.
func (m *Manager) returnDestination(c *gin.Context, runtime *Runtime, email, returnTo string) string {
	now := time.Now().UTC()

	switch {
	case validOIDCReturn(returnTo):
		m.setOIDCSessionCookie(c, email, now.Add(flowTTL))

		return returnTo
	case validOAuthReturn(returnTo) && constantEqual(email, runtime.settings.AllowedGoogleEmail):
		m.setMCPSessionCookie(
			c, email, now.Add(settings.SecondsDuration(runtime.settings.MCPSessionTimeoutSeconds)),
		)

		return returnTo
	default:
		return "/"
	}
}

// answerLogin ends a sign-in made by the page itself, without redirection.
func (m *Manager) answerLogin(c *gin.Context, runtime *Runtime, email, returnTo string) {
	c.Header("Cache-Control", "no-store")

	if destination := m.returnDestination(c, runtime, email, returnTo); destination != "/" {
		c.JSON(http.StatusOK, gin.H{"redirectTo": destination})

		return
	}

	c.JSON(http.StatusOK, gin.H{keyAuthenticated: true})
}
