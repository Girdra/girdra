package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/visitor"
)

const (
	// The cookies are named apart from the session of the application, and scoped to the public API.
	visitorSessionCookie = "girdra_portal_session"
	visitorStateCookie   = "girdra_portal_state"
	visitorCookiePath    = "/api/public/v1"
	visitorStatePath     = "/api/public/v1/auth"
	visitorStateTTL      = 10 * time.Minute
	visitorCallbackPath  = "/api/public/v1/auth/github/callback"
	visitorDefaultReturn = "/portal"
)

// visitorAuth holds what the sign-in of portal visitors needs beyond the service.
type visitorAuth struct {
	service      *visitor.Service
	clientID     string
	clientSecret string
	production   bool
	allowHTTP    bool
	// turnstileSiteKey is public: the browser needs it to show the challenge.
	turnstileSiteKey string
}

// ConfigureVisitors wires the sign-in of portal visitors. Without a client id
// and secret in the configuration, nobody can sign in.
func ConfigureVisitors(h *Handler, service *visitor.Service, cfg config.Config) {
	h.visitors = visitorAuth{
		service: service, clientID: cfg.PortalGitHubClientID, clientSecret: cfg.PortalGitHubClientSecret,
		production: cfg.Production(), allowHTTP: cfg.AllowInsecureHTTP,
	}

	if cfg.PortalTurnstileSecretKey != "" {
		h.visitors.turnstileSiteKey = cfg.PortalTurnstileSiteKey
	}
}

func (a visitorAuth) enabled() bool {
	return a.service != nil && a.clientID != "" && a.clientSecret != ""
}

// secure tells whether the cookies carry the Secure attribute: always in
// production, except on plain HTTP once the operator allows it.
func (a visitorAuth) secure(c *gin.Context) bool {
	return a.production && (!a.allowHTTP || c.Scheme() == schemeHTTPS)
}

func (h *Handler) githubForVisitors() github.Client {
	return github.Client{
		APIBaseURL: h.githubAPIBaseURL, OAuthBaseURL: h.githubOAuthBaseURL,
		ClientID: h.visitors.clientID, ClientSecret: h.visitors.clientSecret,
	}
}

// onPortalHost tells whether the request reaches a registered portal host. The
// sign-in works there only, so that its cookie never exists on the application origin.
func (h *Handler) onPortalHost(c *gin.Context) bool {
	return h.portal != nil && h.portal.IsPortalHost(c.Request.Context(), c.Request.Host)
}

// currentVisitor returns the signed-in visitor of a request, if any.
func (h *Handler) currentVisitor(c *gin.Context) (visitor.Visitor, bool) {
	if h.visitors.service == nil {
		return visitor.Visitor{}, false
	}

	token, err := c.Cookie(visitorSessionCookie)
	if err != nil {
		return visitor.Visitor{}, false
	}

	value, err := h.visitors.service.Authenticate(c.Request.Context(), token)

	return value, err == nil
}

type visitorJSON struct {
	ID        string `json:"id"`
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
}

func (h *Handler) registerPortalVisitors(group *gin.RouterGroup) {
	group.GET("/me", h.visitorMe)
	group.GET("/auth/github/login", h.visitorLogin)
	group.GET("/auth/github/callback", h.visitorCallback)
	group.POST("/auth/signout", h.visitorSignOut)
}

func (h *Handler) visitorMe(c *gin.Context) {
	body := gin.H{"signInAvailable": h.visitors.enabled() && h.onPortalHost(c), "visitor": nil}
	if h.visitors.turnstileSiteKey != "" {
		body["turnstileSiteKey"] = h.visitors.turnstileSiteKey
	}

	if value, ok := h.currentVisitor(c); ok {
		body["visitor"] = visitorJSON{ID: value.ID, Login: value.Login, AvatarURL: value.AvatarURL}
	}

	c.JSON(http.StatusOK, body)
}

func (h *Handler) visitorLogin(c *gin.Context) {
	if !h.visitors.enabled() || !h.onPortalHost(c) {
		c.Status(http.StatusNotFound)

		return
	}

	nonce, err := randomHex(16)
	if err != nil {
		c.Status(http.StatusInternalServerError)

		return
	}

	returnTo := localReturnTo(c.Query("returnTo"))
	redirectURI := c.Scheme() + "://" + c.Request.Host + visitorCallbackPath

	// No scope: the public profile is all the portal reads.
	target, err := h.githubForVisitors().OAuthURL(nonce, redirectURI, nil)
	if err != nil {
		c.Status(http.StatusInternalServerError)

		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		visitorStateCookie, nonce+"."+base64.RawURLEncoding.EncodeToString([]byte(returnTo)),
		int(visitorStateTTL.Seconds()), visitorStatePath, "", h.visitors.secure(c), true,
	)
	c.Redirect(http.StatusFound, target)
}

func (h *Handler) visitorCallback(c *gin.Context) {
	if !h.visitors.enabled() || !h.onPortalHost(c) {
		c.Status(http.StatusNotFound)

		return
	}

	cookie, _ := c.Cookie(visitorStateCookie)
	h.clearVisitorCookie(c, visitorStateCookie, visitorStatePath)

	nonce, returnTo, ok := parseVisitorState(cookie)
	if !ok || subtle.ConstantTimeCompare([]byte(nonce), []byte(c.Query("state"))) != 1 {
		c.Redirect(http.StatusFound, withSignInResult(visitorDefaultReturn, "failed"))

		return
	}

	if c.Query("error") != "" || c.Query("code") == "" {
		c.Redirect(http.StatusFound, withSignInResult(returnTo, "cancelled"))

		return
	}

	profile, err := h.githubVisitorProfile(c.Request.Context(), c.Query("code"))
	if err != nil {
		c.Redirect(http.StatusFound, withSignInResult(returnTo, "failed"))

		return
	}

	token, _, err := h.visitors.service.SignIn(c.Request.Context(), profile)

	switch {
	case errors.Is(err, visitor.ErrBlocked):
		c.Redirect(http.StatusFound, withSignInResult(returnTo, "blocked"))

		return
	case err != nil:
		c.Redirect(http.StatusFound, withSignInResult(returnTo, "failed"))

		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		visitorSessionCookie, token, int(visitor.SessionTTL.Seconds()), visitorCookiePath, "",
		h.visitors.secure(c), true,
	)
	c.Redirect(http.StatusFound, returnTo)
}

// githubVisitorProfile trades the code for the public profile. The GitHub
// access token lives for this call only: it is never stored.
func (h *Handler) githubVisitorProfile(ctx context.Context, code string) (visitor.Profile, error) {
	client := h.githubForVisitors()

	token, err := client.Exchange(ctx, code)
	if err != nil {
		return visitor.Profile{}, err
	}

	user, err := client.CurrentUser(ctx, token)
	if err != nil {
		return visitor.Profile{}, err
	}

	return visitor.Profile{Provider: visitor.ProviderGitHub, ProviderID: user.ID, Login: user.Login}, nil
}

func (h *Handler) visitorSignOut(c *gin.Context) {
	if token, err := c.Cookie(visitorSessionCookie); err == nil && h.visitors.service != nil {
		_ = h.visitors.service.SignOut(c.Request.Context(), token)
	}

	h.clearVisitorCookie(c, visitorSessionCookie, visitorCookiePath)
	c.Status(http.StatusNoContent)
}

func (h *Handler) clearVisitorCookie(c *gin.Context, name, path string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, path, "", h.visitors.secure(c), true)
}

func parseVisitorState(cookie string) (string, string, bool) {
	nonce, encoded, found := strings.Cut(cookie, ".")
	if !found || nonce == "" {
		return "", "", false
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", false
	}

	return nonce, localReturnTo(string(raw)), true
}

// localReturnTo keeps a path on this host; anything else goes to the portal.
func localReturnTo(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		strings.HasPrefix(value, "/\\") || parsed.Host != "" || parsed.Scheme != "" {
		return visitorDefaultReturn
	}

	return value
}

func withSignInResult(returnTo, result string) string {
	parsed, err := url.Parse(returnTo)
	if err != nil {
		return visitorDefaultReturn + "?signin=" + result
	}

	query := parsed.Query()
	query.Set("signin", result)
	parsed.RawQuery = query.Encode()

	return parsed.String()
}

func randomHex(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

type visitorAdminBody struct {
	ID         string    `json:"id"`
	Login      string    `json:"login"`
	AvatarURL  string    `json:"avatarUrl"`
	Blocked    bool      `json:"blocked"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

type (
	visitorListOutput  struct{ Body []visitorAdminBody }
	visitorOutput      struct{ Body visitorAdminBody }
	visitorBlockedPath struct {
		ID   string `path:"id"`
		Body struct {
			Blocked bool `json:"blocked"`
		}
	}
)

func visitorAdminOf(value visitor.Visitor) visitorAdminBody {
	return visitorAdminBody{
		ID: value.ID, Login: value.Login, AvatarURL: value.AvatarURL, Blocked: value.Blocked,
		CreatedAt: value.CreatedAt, LastSeenAt: value.LastSeenAt,
	}
}

func (h *Handler) registerPortalVisitorsAdmin(api huma.API) {
	// Under /settings, which only the owner reaches.
	reg(api, http.MethodGet, "/api/v1/settings/portal/visitors", "list-portal-visitors", h.listPortalVisitors)
	reg(api, http.MethodPut, "/api/v1/settings/portal/visitors/{id}", "block-portal-visitor", h.blockPortalVisitor)
}

func (h *Handler) listPortalVisitors(ctx context.Context, _ *struct{}) (*visitorListOutput, error) {
	if h.visitors.service == nil {
		return nil, problem(domain.ErrNotFound)
	}

	values, err := h.visitors.service.List(ctx)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]visitorAdminBody, 0, len(values))
	for _, value := range values {
		out = append(out, visitorAdminOf(value))
	}

	return &visitorListOutput{Body: out}, nil
}

func (h *Handler) blockPortalVisitor(ctx context.Context, input *visitorBlockedPath) (*visitorOutput, error) {
	if h.visitors.service == nil {
		return nil, problem(domain.ErrNotFound)
	}

	value, err := h.visitors.service.SetBlocked(ctx, input.ID, input.Body.Blocked)
	if err != nil {
		return nil, problem(err)
	}

	return &visitorOutput{Body: visitorAdminOf(value)}, nil
}
