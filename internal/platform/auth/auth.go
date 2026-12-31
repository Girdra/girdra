package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/notification"
	"girdra.dev/girdra/internal/platform/config"
	"girdra.dev/girdra/internal/platform/httpproblem"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"girdra.dev/girdra/internal/setup"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

const (
	flowCookie        = "girdra_oidc_flow"
	consentCookie     = "girdra_mcp_consent"
	mcpSessionCookie  = "girdra_mcp_session"
	oidcSessionCookie = "girdra_oidc_session"
	deviceCookie      = "girdra_device"
	flowTTL           = 10 * time.Minute
	consentTTL        = 5 * time.Minute
	deviceCookieTTL   = 365 * 24 * time.Hour

	// Members of the session payload returned by the /me and /session endpoints.
	keyAuthenticated = "authenticated"
	keyEmail         = "email"

	// developmentEmail identifies the implicit user when authentication is disabled.
	developmentEmail = "development@local"
)

type claims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	Nonce         string `json:"nonce"`
}

type flow struct {
	State     string    `json:"state"`
	Nonce     string    `json:"nonce"`
	ReturnTo  string    `json:"return_to,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ConsentTransaction struct {
	ClientID, RedirectURI, State, Challenge, Method, Resource, Scope string
	Nonce                                                            string
	CSRF                                                             string
	ExpiresAt                                                        time.Time
}

type mcpSession struct {
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Runtime struct {
	settings      settings.RuntimeSettings
	setupRequired bool
	production    bool
	allowHTTP     bool
	oauth         *oauth2.Config
	verifier      *oidc.IDTokenVerifier
	cookies       *codec
	// discover finds the provider when it did not answer at start.
	discover func(context.Context) (*oidc.Provider, error)
}

type ProviderLoader func(context.Context, string) (*oidc.Provider, error)

// providerRetryDelay spaces the discoveries of a provider that is down, so
// that sign-in requests do not wait for it one after the other.
const providerRetryDelay = 10 * time.Second

// Builder prepares the sign-in settings of a configuration.
type Builder struct {
	production   bool
	allowHTTP    bool
	loadProvider ProviderLoader
	mu           sync.Mutex
	provider     *oidc.Provider
	issuer       string
	failure      error
	failedAt     time.Time
}

// NewBuilder returns a builder that discovers providers over the network.
func NewBuilder(cfg config.Config) *Builder {
	return &Builder{
		production:   cfg.Production(),
		allowHTTP:    cfg.AllowInsecureHTTP,
		loadProvider: oidc.NewProvider,
	}
}

// Build makes the runtime of a configuration. An OIDC provider that does not
// answer is discovered again at the next OIDC sign-in: the other sign-in
// methods must work meanwhile.
func (b *Builder) Build(
	ctx context.Context,
	state settings.State,
) (any, error) {
	value := state.Settings

	runtime := &Runtime{
		settings:      value,
		setupRequired: state.SetupRequired,
		production:    b.production,
		allowHTTP:     b.allowHTTP,
		cookies:       newCodec(value.SessionSecret),
	}
	if state.SetupRequired || value.AuthDisabled || !value.OIDCEnabled() {
		return runtime, nil
	}

	runtime.discover = func(ctx context.Context) (*oidc.Provider, error) {
		return b.providerFor(ctx, value.EffectiveOIDCIssuer())
	}

	if provider, err := runtime.discover(ctx); err == nil {
		runtime.oauth, runtime.verifier = oidcClient(value, provider)
	}

	return runtime, nil
}

// CheckIssuer verifies that an issuer publishes a valid OIDC configuration.
func (b *Builder) CheckIssuer(ctx context.Context, issuer string) error {
	_, err := b.discover(ctx, issuer)

	return err
}

func (b *Builder) providerFor(ctx context.Context, issuer string) (*oidc.Provider, error) {
	b.mu.Lock()

	if b.issuer == issuer {
		if b.provider != nil || time.Since(b.failedAt) < providerRetryDelay {
			defer b.mu.Unlock()

			return b.provider, b.failure
		}
	}

	b.mu.Unlock()

	return b.discover(ctx, issuer)
}

func (b *Builder) discover(ctx context.Context, issuer string) (*oidc.Provider, error) {
	discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	provider, err := b.loadProvider(discoveryCtx, issuer)
	if err != nil {
		err = fmt.Errorf("discover OIDC provider: %w", err)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	switch {
	case err == nil:
		b.issuer, b.provider, b.failure = issuer, provider, nil
	case b.issuer != issuer || b.provider == nil:
		b.issuer, b.provider, b.failure, b.failedAt = issuer, nil, err, time.Now()
	}

	return provider, err
}

func oidcClient(
	value settings.RuntimeSettings,
	provider *oidc.Provider,
) (*oauth2.Config, *oidc.IDTokenVerifier) {
	return &oauth2.Config{
		ClientID:     value.GoogleClientID,
		ClientSecret: value.GoogleClientSecret,
		RedirectURL:  value.GoogleRedirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}, provider.Verifier(&oidc.Config{ClientID: value.GoogleClientID})
}

// oidcClient returns the provider client, discovering it if it was not available.
func (r *Runtime) oidcClient(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	if r.oauth != nil {
		return r.oauth, r.verifier, nil
	}

	if r.discover == nil {
		return nil, nil, errors.New("OIDC provider is not configured")
	}

	provider, err := r.discover(ctx)
	if err != nil {
		return nil, nil, err
	}

	client, verifier := oidcClient(r.settings, provider)

	return client, verifier, nil
}

type Manager struct {
	controller        *settings.Controller
	refreshRepository RefreshTokenRepository
	passkeys          PasskeyRepository
	passkeyRateMu     sync.Mutex
	passkeyRate       map[string]passkeyRateWindow
	notifications     LoginNotifier
	securityAudit     *securityaudit.Service
	members           MemberDirectory
	oidcSessions      OIDCSessionDirectory
	accounts          *account.Service
	recovery          RecoveryMailer
	limits            passwordLimits
	setup             *setup.Service
}

// MemberDirectory admits the invited members of the household. The owner is
// the address of the settings and never goes through it.
type MemberDirectory interface {
	// Admit records the sign-in of an invited address. Name and picture are
	// empty when the sign-in method does not know them.
	Admit(ctx context.Context, owner, email, name, picture string) (actor.Actor, error)
	// Lookup returns the actor of an active member.
	Lookup(ctx context.Context, owner, email string) (actor.Actor, error)
	// RecordOwner keeps the owner's name and picture for the members.
	RecordOwner(ctx context.Context, owner, name, picture string) error
}

// SetMemberDirectory lets invited members sign in.
func (m *Manager) SetMemberDirectory(directory MemberDirectory) { m.members = directory }

func (m *Manager) SetOIDCSessionDirectory(directory OIDCSessionDirectory) {
	m.oidcSessions = directory
}

type LoginNotifier interface {
	Notify(context.Context, notification.Notification, bool) (notification.Notification, error)
}

func NewManager(
	controller *settings.Controller,
) *Manager {
	return &Manager{controller: controller, limits: newPasswordLimits()}
}

func NewManagerWithRefresh(
	controller *settings.Controller,
	repository RefreshTokenRepository,
) *Manager {
	return &Manager{controller: controller, refreshRepository: repository, limits: newPasswordLimits()}
}

func NewManagerWithSecurity(
	controller *settings.Controller,
	repository RefreshTokenRepository,
	notifications *notification.Service,
	audit *securityaudit.Service,
) *Manager {
	return &Manager{
		controller: controller, refreshRepository: repository,
		notifications: notifications, securityAudit: audit, limits: newPasswordLimits(),
	}
}

func (m *Manager) notifyNewDevice(ctx context.Context, email string, metadata SessionMetadata) error {
	notifyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if m.notifications == nil {
		return errors.New("security notification service is not configured")
	}

	body := "Une nouvelle connexion a été détectée depuis " + metadata.Device + "."
	if metadata.ApproxIP != "" {
		body += " Adresse réseau approximative : " + metadata.ApproxIP + "."
	}

	_, err := m.notifications.Notify(notifyCtx, notification.Notification{
		UserID: email, Type: "security.new_device",
		Severity: notification.SeverityWarning,
		Title:    "Nouvelle connexion détectée",
		Body:     body,
		Route:    "/parametres",
	}, true)

	return err
}

func (m *Manager) auditNewDeviceLogin(ctx context.Context, email, outcome string) {
	if m.securityAudit != nil {
		_ = m.securityAudit.Record(
			ctx, email, "user", "account.login.new_device", "account", outcome,
		)
	}
}

func (m *Manager) issueNewDeviceRefresh(
	ctx context.Context,
	email, name, picture string,
	metadata SessionMetadata,
	now time.Time,
) (string, error) {
	if m.securityAudit != nil {
		if err := m.securityAudit.Record(
			ctx,
			email,
			"user",
			"account.login.new_device",
			"account",
			"started",
		); err != nil {
			return "", err
		}
	}

	refresh, err := m.issueRefreshTokenWithMetadata(
		ctx, email, name, picture, "", now, now.Add(refreshTokenTTL), nil, metadata,
	)
	if err != nil {
		m.auditNewDeviceLogin(ctx, email, "failure")

		return "", err
	}

	if err := m.notifyNewDevice(ctx, email, metadata); err != nil {
		revokeErr := m.revokeRefreshFamily(ctx, refresh)
		m.auditNewDeviceLogin(ctx, email, "failure")

		if revokeErr != nil {
			return "", errors.Join(
				fmt.Errorf("new-device notification failed: %w", err),
				fmt.Errorf("new-device refresh-family revocation failed: %w", revokeErr),
			)
		}

		return "", err
	}

	m.auditNewDeviceLogin(ctx, email, "success")

	return refresh, nil
}

func (m *Manager) Controller() *settings.Controller { return m.controller }
func (m *Manager) runtime() *Runtime {
	snapshot := m.controller.Current()
	if snapshot == nil {
		return nil
	}

	runtime, _ := snapshot.Runtime.(*Runtime)

	return runtime
}

func (m *Manager) Register(router *gin.Engine) {
	group := router.Group("/api/auth")
	group.GET("/login", m.login)
	group.GET("/callback", m.callback)
	group.GET("/session", m.currentSession)
	group.POST("/refresh", m.refresh)
	group.POST("/revoke-all", m.revokeAll)
	group.POST("/logout", m.logout)
	group.GET("/sessions", m.activeSessions)
	group.DELETE("/sessions/:id", m.revokeSession)
	group.GET("/passkeys", m.Middleware(), m.listPasskeys)
	group.POST("/passkeys/registration/options", m.Middleware(), m.beginPasskeyRegistration)
	group.POST("/passkeys/registration/verify", m.Middleware(), m.finishPasskeyRegistration)
	group.PATCH("/passkeys/:id", m.Middleware(), m.renamePasskey)
	group.DELETE("/passkeys/:id", m.Middleware(), m.deletePasskey)
	group.DELETE("/passkeys/members/:email", m.Middleware(), m.deleteMemberPasskeys)
	group.POST("/passkeys/login/options", m.beginPasskeyLogin)
	group.POST("/passkeys/login/verify", m.finishPasskeyLogin)
	m.registerPasswords(group)
	m.registerSetup(router)
}

func (m *Manager) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		runtime := m.runtime()
		if runtime == nil || runtime.setupRequired {
			setupRequired(c)

			return
		}

		if runtime.settings.AuthDisabled {
			c.Set("user_email", developmentEmail)
			ctx := actor.With(c.Request.Context(), actor.Owner(developmentEmail, "Développement", ""))
			c.Request = c.Request.WithContext(WithScopes(ctx, []string{scopeRead, scopeWrite}))
			c.Next()

			return
		}

		if claims, ok := m.bearerClaims(c); ok {
			person, known := m.actorFor(c.Request.Context(), runtime, claims)
			if !known {
				unauthorized(c)

				return
			}

			c.Set("user_email", claims.Email)
			ctx := actor.With(c.Request.Context(), person)
			c.Request = c.Request.WithContext(WithScopes(ctx, claims.Scope))
			c.Next()

			return
		}

		unauthorized(c)
	}
}

func (m *Manager) login(c *gin.Context) {
	returnTo := c.Query("returnTo")
	if returnTo != "" && !validOIDCReturn(returnTo) && !validOAuthReturn(returnTo) {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	m.beginLogin(c, returnTo)
}

func (m *Manager) beginLogin(c *gin.Context, returnTo string) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if runtime.settings.AuthDisabled {
		c.JSON(
			http.StatusOK,
			gin.H{keyEmail: developmentEmail, "auth_disabled": true},
		)

		return
	}

	if !runtime.settings.OIDCEnabled() {
		c.Redirect(http.StatusFound, loginPage(returnTo, ""))

		return
	}

	client, _, err := runtime.oidcClient(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		c.Redirect(http.StatusFound, loginPage(returnTo, errorOIDCUnavailable))

		return
	}

	state, err := randomToken()
	if err != nil {
		serverError(c, err)

		return
	}

	nonce, err := randomToken()
	if err != nil {
		serverError(c, err)

		return
	}

	encoded, err := runtime.cookies.encode(
		flow{
			State:     state,
			Nonce:     nonce,
			ReturnTo:  returnTo,
			ExpiresAt: time.Now().UTC().Add(flowTTL),
		},
	)
	if err != nil {
		serverError(c, err)

		return
	}

	runtime.setCookie(c, runtime.cookieName(flowCookie), encoded, int(flowTTL.Seconds()))
	c.Redirect(
		http.StatusFound,
		client.AuthCodeURL(
			state,
			oidc.Nonce(nonce),
			oauth2.AccessTypeOnline,
		),
	)
}

func (m *Manager) callback(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if runtime.settings.AuthDisabled {
		c.Redirect(http.StatusFound, "/")

		return
	}

	cookie, err := c.Cookie(runtime.cookieName(flowCookie))
	if err != nil {
		unauthorized(c)

		return
	}

	runtime.clearCookie(c, runtime.cookieName(flowCookie))

	var pending flow
	if err = runtime.cookies.decode(cookie, &pending); err != nil ||
		time.Now().UTC().After(pending.ExpiresAt) ||
		!constantEqual(pending.State, c.Query("state")) {
		unauthorized(c)

		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	client, verifier, err := runtime.oidcClient(ctx)
	if err != nil {
		_ = c.Error(err)
		c.Redirect(http.StatusFound, loginPage(pending.ReturnTo, errorOIDCUnavailable))

		return
	}

	token, err := client.Exchange(ctx, c.Query("code"))
	if err != nil {
		unauthorized(c)

		return
	}

	raw, ok := token.Extra("id_token").(string)
	if !ok {
		unauthorized(c)

		return
	}

	idToken, err := verifier.Verify(ctx, raw)
	if err != nil {
		unauthorized(c)

		return
	}

	var identity claims
	if err = idToken.Claims(&identity); err != nil ||
		!constantEqual(identity.Nonce, pending.Nonce) {
		unauthorized(c)

		return
	}

	if !identity.EmailVerified {
		// Anyone could otherwise claim an invited address at some providers.
		c.Redirect(http.StatusFound, loginPage(pending.ReturnTo, errorUnverifiedEmail))

		return
	}

	email := strings.ToLower(identity.Email)

	isOwner := constantEqual(email, runtime.settings.AllowedGoogleEmail)
	if !isOwner && !m.admitMember(c, runtime, identity, pending.ReturnTo) {
		return
	}

	if isOwner {
		m.recordOwner(c, runtime, identity.Name, identity.Picture)
	}

	if !m.openSession(c, runtime, email, identity.Name, identity.Picture) {
		return
	}

	c.Redirect(http.StatusFound, m.returnDestination(c, runtime, email, pending.ReturnTo))
}

// notInvitedPath is where a verified address that is not a member of
// the household lands.
const notInvitedPath = loginPath + "?erreur=" + errorNotInvited

// admitMember lets an invited address sign in. It answers the request itself
// when the address is not invited or the directory fails. returnTo is kept, so
// that the person can go on with another sign-in method.
func (m *Manager) admitMember(
	c *gin.Context,
	runtime *Runtime,
	identity claims,
	returnTo string,
) bool {
	if m.members == nil {
		c.Redirect(http.StatusFound, loginPage(returnTo, errorNotInvited))

		return false
	}

	_, err := m.members.Admit(
		c.Request.Context(),
		runtime.settings.AllowedGoogleEmail,
		strings.ToLower(identity.Email),
		identity.Name,
		identity.Picture,
	)
	if err == nil {
		return true
	}

	if errors.Is(err, actor.ErrNotInvited) || errors.Is(err, domain.ErrNotFound) {
		c.Redirect(http.StatusFound, loginPage(returnTo, errorNotInvited))

		return false
	}

	serverError(c, err)

	return false
}

func (m *Manager) MCPLoginMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		runtime := m.runtime()
		if runtime == nil || runtime.setupRequired {
			setupRequired(c)

			return
		}

		if runtime.settings.AuthDisabled {
			c.Set("user_email", developmentEmail)
			c.Next()

			return
		}

		if value, err := c.Cookie(runtime.cookieName(mcpSessionCookie)); err == nil {
			var session mcpSession
			if runtime.cookies.decode(value, &session) == nil &&
				time.Now().UTC().Before(session.ExpiresAt) &&
				constantEqual(
					strings.ToLower(session.Email),
					runtime.settings.AllowedGoogleEmail,
				) {
				c.Set("user_email", session.Email)
				c.Next()

				return
			}
		}

		m.beginLogin(c, c.Request.URL.RequestURI())
		c.Abort()
	}
}

// OIDCLoginMiddleware authenticates an OIDC authorization request using a
// short-lived, encrypted browser session. MCP keeps its owner-only session
// middleware and is not widened to household members.
func (m *Manager) OIDCLoginMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		runtime := m.runtime()
		if runtime == nil || runtime.setupRequired {
			setupRequired(c)

			return
		}

		if runtime.settings.AuthDisabled {
			person := actor.Owner(developmentEmail, "Development", "")
			c.Set("user_email", developmentEmail)
			c.Request = c.Request.WithContext(actor.With(c.Request.Context(), person))
			c.Next()

			return
		}

		value, err := c.Cookie(runtime.cookieName(oidcSessionCookie))
		if err != nil {
			m.redirectOIDCLogin(c)
			c.Abort()

			return
		}

		var session mcpSession
		if runtime.cookies.decode(value, &session) != nil ||
			!time.Now().UTC().Before(session.ExpiresAt) {
			m.clearOIDCSessionCookie(c)
			m.redirectOIDCLogin(c)
			c.Abort()

			return
		}

		owner := strings.ToLower(runtime.settings.AllowedGoogleEmail)

		var person actor.Actor
		if constantEqual(strings.ToLower(session.Email), owner) {
			person = actor.Owner(owner, "", "")
		} else if m.members != nil {
			person, err = m.members.Lookup(c.Request.Context(), owner, session.Email)
		}

		if err != nil || person.Email == "" {
			m.clearOIDCSessionCookie(c)
			c.Redirect(http.StatusFound, notInvitedPath)
			c.Abort()

			return
		}

		c.Set("user_email", person.Email)
		c.Request = c.Request.WithContext(actor.With(c.Request.Context(), person))
		c.Next()
	}
}

func (m *Manager) redirectOIDCLogin(c *gin.Context) {
	returnTo := c.Request.URL.RequestURI()
	if !validOIDCReturn(returnTo) {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	c.Redirect(http.StatusFound, "/connexion?returnTo="+url.QueryEscape(returnTo))
}

func (m *Manager) StartConsent(
	c *gin.Context,
	tx ConsentTransaction,
) (string, error) {
	runtime := m.runtime()
	if runtime == nil {
		return "", errors.New("auth runtime unavailable")
	}

	csrf, err := randomToken()
	if err != nil {
		return "", err
	}

	tx.CSRF, tx.ExpiresAt = csrf, time.Now().UTC().Add(consentTTL)

	encoded, err := runtime.cookies.encode(tx)
	if err != nil {
		return "", err
	}

	runtime.setCookie(c, runtime.cookieName(consentCookie), encoded, int(consentTTL.Seconds()))

	return csrf, nil
}

func (m *Manager) ConsumeConsent(
	c *gin.Context,
	csrf string,
) (ConsentTransaction, error) {
	runtime := m.runtime()
	if runtime == nil {
		return ConsentTransaction{}, errors.New("auth runtime unavailable")
	}

	encoded, err := c.Cookie(runtime.cookieName(consentCookie))
	runtime.clearCookie(c, runtime.cookieName(consentCookie))

	if err != nil {
		return ConsentTransaction{}, err
	}

	var tx ConsentTransaction
	if err = runtime.cookies.decode(encoded, &tx); err != nil ||
		time.Now().UTC().After(tx.ExpiresAt) ||
		!constantEqual(tx.CSRF, csrf) {
		return ConsentTransaction{}, errors.New("invalid consent transaction")
	}

	return tx, nil
}

func validOAuthReturn(value string) bool {
	u, err := url.Parse(value)

	return err == nil && !u.IsAbs() && u.Host == "" &&
		u.Path == "/oauth/authorize"
}

func validOIDCReturn(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" {
		return false
	}

	if u.Path == "/oauth/oidc/authorize" {
		return true
	}

	const consentPrefix = "/oauth/oidc/credential-grants/consent/"
	if !strings.HasPrefix(u.Path, consentPrefix) || u.RawQuery != "" {
		return false
	}

	id := strings.TrimPrefix(u.Path, consentPrefix)
	if len(id) != 36 {
		return false
	}

	for index, value := range id {
		switch index {
		case 8, 13, 18, 23:
			if value != '-' {
				return false
			}
		default:
			if (value < '0' || value > '9') && (value < 'a' || value > 'f') {
				return false
			}
		}
	}

	return true
}

func (m *Manager) currentSession(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if runtime.settings.AuthDisabled {
		c.JSON(
			http.StatusOK,
			gin.H{
				keyAuthenticated: true, keyEmail: developmentEmail,
				"role": actor.RoleOwner,
			},
		)

		return
	}

	if claims, ok := m.bearerClaims(c); ok {
		person, _ := m.actorFor(c.Request.Context(), runtime, claims)
		c.Header("Cache-Control", "no-store")
		c.JSON(
			http.StatusOK,
			gin.H{
				keyAuthenticated: true,
				keyEmail:         claims.Email,
				"name":           claims.Name,
				"picture":        claims.Picture,
				"role":           person.Role,
				"memberId":       person.MemberID,
			},
		)

		return
	}

	c.JSON(http.StatusOK, gin.H{keyAuthenticated: false})
}

func (m *Manager) logout(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if m.refreshRepository != nil {
		if value, err := c.Cookie(runtime.cookieName(refreshCookie)); err == nil && value != "" {
			if revokeErr := m.revokeRefreshFamily(
				c.Request.Context(),
				value,
			); revokeErr != nil {
				serverError(c, revokeErr)

				return
			}
		}
	}

	m.clearRefreshCookie(c)
	c.Status(http.StatusNoContent)
}

func (r *Runtime) setCookie(c *gin.Context, name, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		name,
		value,
		maxAge,
		"/",
		"",
		r.secureCookies(c),
		true,
	)
}

// secureCookies tells whether cookies carry the Secure attribute. In production they always do,
// except for a plain HTTP request once the operator has set ALLOW_INSECURE_HTTP.
func (r *Runtime) secureCookies(c *gin.Context) bool {
	return r.production && (!r.allowHTTP || c.Scheme() == "https")
}

func (r *Runtime) cookieName(name string) string {
	domain := strings.NewReplacer(".", "_", "-", "_").Replace(
		strings.ToLower(strings.TrimSpace(r.settings.AppDomain)),
	)
	if domain == "" {
		return name
	}

	return name + "_" + domain
}

func (r *Runtime) clearCookie(
	c *gin.Context,
	name string,
) {
	r.setCookie(c, name, "", -1)
}

func (m *Manager) setMCPSessionCookie(
	c *gin.Context,
	email string,
	expiresAt time.Time,
) {
	runtime := m.runtime()
	if runtime == nil {
		return
	}

	value, err := runtime.cookies.encode(
		mcpSession{Email: email, ExpiresAt: expiresAt},
	)
	if err != nil {
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		runtime.cookieName(mcpSessionCookie),
		value,
		int(time.Until(expiresAt).Seconds()),
		"/oauth",
		"",
		runtime.secureCookies(c),
		true,
	)
}

func (m *Manager) setOIDCSessionCookie(
	c *gin.Context,
	email string,
	expiresAt time.Time,
) {
	runtime := m.runtime()
	if runtime == nil {
		return
	}

	value, err := runtime.cookies.encode(mcpSession{Email: email, ExpiresAt: expiresAt})
	if err != nil {
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		runtime.cookieName(oidcSessionCookie),
		value,
		int(time.Until(expiresAt).Seconds()),
		"/oauth/oidc",
		"",
		runtime.secureCookies(c),
		true,
	)
}

func (m *Manager) clearOIDCSessionCookie(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil {
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(runtime.cookieName(oidcSessionCookie), "", -1, "/oauth/oidc", "", runtime.secureCookies(c), true)
}

func (m *Manager) setDeviceCookie(c *gin.Context, value string, maxAge int) {
	runtime := m.runtime()
	if runtime == nil {
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		runtime.cookieName(deviceCookie),
		value,
		maxAge,
		"/api/auth",
		"",
		runtime.secureCookies(c),
		true,
	)
}

func setupRequired(c *gin.Context) {
	c.Header("Content-Type", "application/problem+json")
	httpproblem.Abort(
		c,
		http.StatusServiceUnavailable,
		"Configuration requise",
		"La configuration d’exécution doit être initialisée avant d’utiliser l’application.",
	)
}

func unauthorized(c *gin.Context) {
	httpproblem.Abort(
		c,
		http.StatusUnauthorized,
		"Non authentifié",
		"Une session valide est requise.",
	)
}

func serverError(c *gin.Context, err error) {
	_ = c.Error(err)
	httpproblem.Abort(c, http.StatusInternalServerError, "Erreur interne", "")
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func constantEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))

	return ha == hb
}

type codec struct{ aead cipher.AEAD }

func newCodec(secret string) *codec {
	key := sha256.Sum256([]byte(secret))

	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err)
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}

	return &codec{aead: aead}
}

func (c *codec) encode(value any) (string, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, c.aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(
		c.aead.Seal(nonce, nonce, plain, nil),
	), nil
}

func (c *codec) decode(encoded string, target any) error {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return err
	}

	if len(raw) < c.aead.NonceSize() {
		return errors.New("invalid cookie")
	}

	nonce, ciphertext := raw[:c.aead.NonceSize()], raw[c.aead.NonceSize():]

	plain, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return err
	}

	return json.Unmarshal(plain, target)
}
