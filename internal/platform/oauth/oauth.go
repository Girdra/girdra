package oauth

import (
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strings"

	"girdra.dev/girdra/internal/credentialgrant"
	"girdra.dev/girdra/internal/mcpauth"
	"girdra.dev/girdra/internal/notification"
	"girdra.dev/girdra/internal/oidcclient"
	"girdra.dev/girdra/internal/oidcprovider"
	"girdra.dev/girdra/internal/platform/auth"
	platformmcp "girdra.dev/girdra/internal/platform/mcp"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service          *mcpauth.Service
	runtime          *settings.Controller
	sessions         *auth.Manager
	notifications    *notification.Service
	securityAudit    *securityaudit.Service
	applications     *oidcclient.Service
	oidcProvider     *oidcprovider.Service
	credentialGrants credentialgrant.Repository
	oidcRate         *oidcRateLimiter
}

func NewHandler(
	service *mcpauth.Service,
	runtime *settings.Controller,
	sessions *auth.Manager,
	notifications *notification.Service,
	audit *securityaudit.Service,
	applications *oidcclient.Service,
	oidcProvider *oidcprovider.Service,
	credentialGrants credentialgrant.Repository,
) *Handler {
	return &Handler{
		service:          service,
		runtime:          runtime,
		sessions:         sessions,
		notifications:    notifications,
		securityAudit:    audit,
		applications:     applications,
		oidcProvider:     oidcProvider,
		credentialGrants: credentialGrants,
		oidcRate:         newOIDCRateLimiter(),
	}
}

const snapshotKey = "mcp_settings_snapshot"

// keyError is the member carrying the OAuth error code in every JSON error response
// and in the redirect query string (RFC 6749 § 4.1.2.1 and § 5.2).
const (
	keyError  = "error"
	keyDetail = "detail"

	oidcUnavailable            = "oidc_unavailable"
	oidcResponseTypeCode       = "code"
	oauthCodeParameter         = "code"
	oauthTokenAuthMethodNone   = "none"
	oauthMetadataResponseTypes = "response_types_supported"
	oauthMetadataScopes        = "scopes_supported"
	oidcDevelopmentEmail       = "development@local"
	oauthTemplateScopes        = "Scopes"
	oauthTemplateCSRF          = "CSRF"
	oauthDecisionAllow         = "allow"
	oauthErrorInvalidToken     = "invalid_token"
	oauthErrorInvalidRequest   = "invalid_request"
	oauthErrorServer           = "server_error"
)

// OAuth grant types advertised by the authorization server metadata.
const (
	grantTypeAuthorizationCode = "authorization_code"
	grantTypeRefreshToken      = "refresh_token"
)

func (h *Handler) snapshot(c *gin.Context) *settings.Snapshot {
	if value, ok := c.Get(snapshotKey); ok {
		if snapshot, ok := value.(*settings.Snapshot); ok {
			return snapshot
		}
	}

	return h.runtime.Current()
}

func (h *Handler) base(c *gin.Context) string {
	snapshot := h.snapshot(c)
	if snapshot == nil {
		return ""
	}

	return strings.TrimSuffix(snapshot.State.Settings.MCPPublicBaseURL, "/")
}

func (h *Handler) enabled(c *gin.Context) {
	snapshot := h.runtime.Current()
	if snapshot == nil || snapshot.State.SetupRequired {
		c.AbortWithStatusJSON(503, gin.H{keyError: "mcp_unavailable"})

		return
	}

	if !snapshot.State.Settings.MCPEnabled {
		c.AbortWithStatusJSON(404, gin.H{keyError: "mcp_disabled"})

		return
	}

	c.Set(snapshotKey, snapshot)
	c.Request = c.Request.WithContext(
		mcpauth.WithRuntimeConfig(c.Request.Context(), snapshot.State.Settings),
	)
	c.Request = platformmcp.WithSettingsSnapshot(c.Request, snapshot)
	c.Next()
}

func (h *Handler) Register(r *gin.Engine) {
	// Registration is owner-managed, not part of the public MCP DCR surface.
	apps := r.Group("/api/auth/oidc-apps", h.sessions.Middleware(), h.ownerApplicationAccess)
	apps.GET("", h.listApplications)
	apps.POST("", h.createApplication)
	apps.PUT("/:key", h.updateApplication)
	apps.DELETE("/:key", h.disableApplication)
	r.PUT("/api/auth/oidc-apps/:key/roles",
		h.sessions.Middleware(), h.applicationRoleAccess, h.configureApplicationRoles)
	r.PUT("/api/auth/oidc-apps/:key/credential-grant-policy",
		h.sessions.Middleware(), h.ownerApplicationAccess, h.configureCredentialGrantPolicy)
	r.GET("/.well-known/oauth-authorization-server", h.enabled, h.metadata)
	r.GET("/.well-known/oauth-protected-resource", h.enabled, h.prm)
	r.GET("/.well-known/oauth-protected-resource/mcp", h.enabled, h.prm)
	r.POST("/oauth/register", h.enabled, h.registrationRateLimit, h.oidcRateLimit("mcp-register", 5), h.register)
	r.GET(
		"/oauth/authorize",
		h.enabled,
		h.sessions.MCPLoginMiddleware(),
		h.authorizeGET,
	)
	r.POST(
		"/oauth/authorize",
		h.enabled,
		h.sessions.MCPLoginMiddleware(),
		h.authorizePOST,
	)
	r.POST("/oauth/token", h.enabled, h.token)
	r.POST("/oauth/revoke", h.enabled, h.revoke)
	r.GET(
		"/oauth/oidc/authorize",
		h.oidcEnabled,
		h.oidcRateLimit("authorize", 60),
		h.sessions.OIDCLoginMiddleware(),
		h.oidcAuthorizeGET,
	)
	r.POST(
		"/oauth/oidc/authorize",
		h.oidcEnabled,
		h.oidcRateLimit("authorize", 60),
		h.sessions.OIDCLoginMiddleware(),
		h.oidcAuthorizePOST,
	)
	r.POST("/oauth/oidc/token", h.oidcEnabled, h.oidcRateLimit("token", 30), h.oidcToken)
	r.GET("/oauth/oidc/userinfo", h.oidcEnabled, h.oidcRateLimit("userinfo", 120), h.oidcUserInfo)
	r.POST("/oauth/oidc/revoke", h.oidcEnabled, h.oidcRateLimit("revoke", 30), h.oidcRevoke)
	r.POST("/oauth/oidc/credential-grants/requests",
		h.oidcEnabled, h.oidcRateLimit("credential-grant-request", 30), h.createCredentialGrantRequest)
	r.GET("/oauth/oidc/credential-grants/consent/:requestId",
		h.oidcEnabled, h.sessions.OIDCLoginMiddleware(), h.credentialGrantConsentGET)
	r.POST("/oauth/oidc/credential-grants/consent/:requestId",
		h.oidcEnabled, h.sessions.OIDCLoginMiddleware(), h.credentialGrantConsentPOST)
	r.GET("/oauth/oidc/revocations", h.oidcEnabled, h.oidcRateLimit("revocations", 120), h.oidcRevocations)
	r.POST(
		"/oauth/oidc/revocations/:eventId/ack",
		h.oidcEnabled,
		h.oidcRateLimit("revocation_ack", 120),
		h.oidcRevocationAck,
	)
	r.POST(
		"/api/auth/oidc-grants/:clientKey/:grantId/revoke",
		h.sessions.Middleware(), h.revokeOIDCGrant,
	)
	r.GET("/.well-known/openid-configuration", h.oidcEnabled, h.oidcMetadata)
	r.GET("/.well-known/jwks.json", h.oidcEnabled, h.oidcJWKS)
	r.GET("/api/auth/mcp-clients", h.sessions.Middleware(), h.listAuthorizedClients)
	r.DELETE("/api/auth/mcp-clients/:id", h.sessions.Middleware(), h.revokeAuthorizedClient)
}

func (h *Handler) listAuthorizedClients(c *gin.Context) {
	subject, _ := c.Get("user_email")

	clients, err := h.service.ListAuthorizedClients(c.Request.Context(), fmt.Sprint(subject))
	if err != nil {
		c.AbortWithStatusJSON(503, gin.H{keyDetail: "La gestion des autorisations MCP n'est pas configurée."})

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"clients": clients})
}

func (h *Handler) revokeAuthorizedClient(c *gin.Context) {
	subject, _ := c.Get("user_email")
	owner := fmt.Sprint(subject)

	clientID := c.Param("id")
	if h.securityAudit != nil {
		if err := h.securityAudit.Record(
			c.Request.Context(), owner, "user", "mcp.client.revoke",
			"mcp-client:"+clientID, "started",
		); err != nil {
			c.AbortWithStatusJSON(
				503,
				gin.H{keyDetail: "La révocation est indisponible tant que le journal de sécurité ne répond pas."},
			)

			return
		}
	}

	if err := h.service.RevokeClient(c.Request.Context(), owner, clientID); err != nil {
		if h.securityAudit != nil {
			_ = h.securityAudit.Record(
				c.Request.Context(), owner, "user", "mcp.client.revoke",
				"mcp-client:"+clientID, "failure",
			)
		}

		c.AbortWithStatusJSON(503, gin.H{keyDetail: "La révocation du client MCP a échoué."})

		return
	}

	if h.securityAudit != nil {
		_ = h.securityAudit.Record(
			c.Request.Context(), owner, "user", "mcp.client.revoke", "mcp-client:"+clientID, "success",
		)
	}

	c.Status(204)
}

func (h *Handler) metadata(c *gin.Context) {
	b := h.base(c)
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(
		200,
		gin.H{
			"issuer":                   b,
			"authorization_endpoint":   b + "/oauth/authorize",
			"token_endpoint":           b + "/oauth/token",
			"registration_endpoint":    b + "/oauth/register",
			"revocation_endpoint":      b + "/oauth/revoke",
			oauthMetadataResponseTypes: []string{oidcResponseTypeCode},
			"grant_types_supported": []string{
				grantTypeAuthorizationCode,
				grantTypeRefreshToken,
			},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{oauthTokenAuthMethodNone},
			oauthMetadataScopes: []string{
				mcpauth.ScopeRead,
				mcpauth.ScopeWrite,
				mcpauth.ScopeOffline,
			},
		},
	)
}

func (h *Handler) prm(c *gin.Context) {
	b := h.base(c)
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(
		200,
		gin.H{
			"resource":                 b + "/mcp",
			"authorization_servers":    []string{b},
			"bearer_methods_supported": []string{"header"},
			oauthMetadataScopes: []string{
				mcpauth.ScopeRead,
				mcpauth.ScopeWrite,
				mcpauth.ScopeOffline,
			},
		},
	)
}

func (h *Handler) register(c *gin.Context) {
	var in mcpauth.RegisterRequest
	if c.ShouldBindJSON(&in) != nil {
		oauthError(
			c,
			400,
			"invalid_client_metadata",
			"Métadonnées client invalides.",
		)

		return
	}

	v, e := h.service.Register(c, in)
	if e != nil {
		oauthError(
			c,
			400,
			"invalid_client_metadata",
			"Métadonnées client invalides.",
		)

		return
	}

	c.JSON(
		201,
		gin.H{
			"client_id":                  v.ID,
			"client_name":                v.Name,
			"redirect_uris":              v.RedirectURIs,
			"token_endpoint_auth_method": oauthTokenAuthMethodNone,
			"grant_types": []string{
				grantTypeAuthorizationCode,
				grantTypeRefreshToken,
			},
			"response_types": []string{oidcResponseTypeCode},
		},
	)
}

type authRequest struct{ ClientID, RedirectURI, State, Challenge, Method, Resource, Scope string }

func readAuth(c *gin.Context) authRequest {
	return authRequest{
		c.Query("client_id"),
		c.Query("redirect_uri"),
		c.Query("state"),
		c.Query("code_challenge"),
		c.Query("code_challenge_method"),
		c.Query("resource"),
		c.Query("scope"),
	}
}

func (h *Handler) authorizeGET(c *gin.Context) {
	q := readAuth(c)

	sc, e := h.service.ValidateAuthorization(
		c,
		q.ClientID,
		q.RedirectURI,
		q.Challenge,
		q.Method,
		q.Resource,
		q.Scope,
	)
	if e != nil {
		oauthError(
			c,
			400,
			oauthErrorInvalidRequest,
			"Requête d’autorisation invalide.",
		)

		return
	}

	csrf, e := h.sessions.StartConsent(
		c,
		auth.ConsentTransaction{
			ClientID:    q.ClientID,
			RedirectURI: q.RedirectURI,
			State:       q.State,
			Challenge:   q.Challenge,
			Method:      q.Method,
			Resource:    q.Resource,
			Scope:       q.Scope,
		},
	)
	if e != nil {
		oauthError(c, 500, oauthErrorServer, "Erreur interne.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "text/html; charset=utf-8")
	_ = consent.Execute(
		c.Writer,
		map[string]any{"Client": q.ClientID, oauthTemplateScopes: sc, oauthTemplateCSRF: csrf},
	)
}

func (h *Handler) authorizePOST(c *gin.Context) {
	tx, e := h.sessions.ConsumeConsent(c, c.PostForm("csrf"))
	if e != nil {
		oauthError(
			c,
			400,
			oauthErrorInvalidRequest,
			"Transaction de consentement invalide ou expirée.",
		)

		return
	}

	q := authRequest{
		tx.ClientID,
		tx.RedirectURI,
		tx.State,
		tx.Challenge,
		tx.Method,
		tx.Resource,
		tx.Scope,
	}

	sc, e := h.service.ValidateAuthorization(
		c,
		q.ClientID,
		q.RedirectURI,
		q.Challenge,
		q.Method,
		q.Resource,
		q.Scope,
	)
	if e != nil {
		oauthError(c, 400, oauthErrorInvalidRequest, "Requête invalide.")

		return
	}

	if c.PostForm("decision") != oauthDecisionAllow {
		redirectError(c, q, "access_denied")

		return
	}

	subject, _ := c.Get("user_email")

	subjectEmail := fmt.Sprint(subject)

	code, e := h.service.Authorize(
		c,
		q.ClientID,
		q.RedirectURI,
		q.Challenge,
		q.Resource,
		subjectEmail,
		sc,
	)
	if e != nil {
		oauthError(c, 500, oauthErrorServer, "Erreur interne.")

		return
	}

	if h.notifications != nil {
		_, _ = h.notifications.Notify(c, notification.Notification{
			UserID:   subjectEmail,
			Type:     "mcp.authorization_granted",
			Severity: notification.SeveritySuccess,
			Title:    "Accès MCP autorisé",
			Body:     "Un client MCP a été autorisé à accéder à vos ressources Girdra.",
			Route:    "/notifications",
			Payload: map[string]string{
				"clientId": q.ClientID,
				"scopes":   strings.Join(sc, " "),
			},
		}, true)
	}

	dest, _ := url.Parse(q.RedirectURI)
	v := dest.Query()
	v.Set(oauthCodeParameter, code)

	if q.State != "" {
		v.Set("state", q.State)
	}

	dest.RawQuery = v.Encode()
	c.Redirect(302, dest.String())
}

func (h *Handler) token(c *gin.Context) {
	if e := c.Request.ParseForm(); e != nil {
		oauthError(c, 400, oauthErrorInvalidRequest, "Requête invalide.")

		return
	}

	if mcpauth.ValidateResource(
		c.PostForm("resource"),
		h.base(c)+"/mcp",
	) != nil {
		oauthError(c, 400, "invalid_target", "Ressource invalide.")

		return
	}

	var (
		p mcpauth.TokenPair
		e error
	)

	switch c.PostForm("grant_type") {
	case grantTypeAuthorizationCode:
		p, e = h.service.ExchangeCode(
			c,
			c.PostForm(oauthCodeParameter),
			c.PostForm("client_id"),
			c.PostForm("redirect_uri"),
			c.PostForm("code_verifier"),
			c.PostForm("resource"),
		)
	case grantTypeRefreshToken:
		p, e = h.service.Refresh(
			c,
			c.PostForm(grantTypeRefreshToken),
			c.PostForm("client_id"),
			c.PostForm("resource"),
			c.PostForm("scope"),
		)
	default:
		e = mcpauth.ErrInvalidGrant
	}

	if e != nil {
		oauthError(c, 400, "invalid_grant", "Autorisation invalide ou expirée.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(200, p)
}

func (h *Handler) revoke(c *gin.Context) {
	_ = c.Request.ParseForm()
	_ = h.service.Revoke(c, c.PostForm("token"))
	c.Status(200)
}

func (h *Handler) ValidateMCPOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")

		snapshot := h.snapshot(c)
		if snapshot == nil ||
			!validMCPOrigin(origin, snapshot.State.Settings.MCPAllowedOrigins) {
			c.AbortWithStatusJSON(403, gin.H{keyError: "invalid_origin"})

			return
		}

		c.Next()
	}
}

func validMCPOrigin(origin string, allowed []string) bool {
	if origin == "" {
		return true
	}

	return slices.Contains(allowed, origin)
}

func (h *Handler) Enabled() gin.HandlerFunc { return h.enabled }

func (h *Handler) Bearer() gin.HandlerFunc {
	return func(c *gin.Context) {
		resource := h.base(c) + "/mcp"

		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			h.unauthorized(c, oauthErrorInvalidToken)

			return
		}

		t, e := h.service.Authenticate(c, parts[1], resource)
		if e != nil {
			h.unauthorized(c, oauthErrorInvalidToken)

			return
		}

		c.Set("mcp_token", t)
		c.Request = platformmcp.WithToken(c.Request, t)
		c.Next()
	}
}

func (h *Handler) unauthorized(c *gin.Context, code string) {
	c.Header(
		"WWW-Authenticate",
		fmt.Sprintf(
			`Bearer resource_metadata="%s/.well-known/oauth-protected-resource/mcp", error="%s"`,
			h.base(c),
			code,
		),
	)
	c.AbortWithStatusJSON(401, gin.H{keyError: code})
}

func oauthError(c *gin.Context, status int, code, description string) {
	c.Header("Cache-Control", "no-store")
	c.JSON(status, gin.H{keyError: code, "error_description": description})
}

func redirectError(c *gin.Context, q authRequest, code string) {
	u, _ := url.Parse(q.RedirectURI)
	v := u.Query()
	v.Set(keyError, code)

	if q.State != "" {
		v.Set("state", q.State)
	}

	u.RawQuery = v.Encode()
	c.Redirect(302, u.String())
}

var consent = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="fr">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <title>Autoriser l’accès à Girdra</title>
  <style>
    :root {
      color-scheme: light dark;
      --background: oklch(0.985 0.004 85);
      --foreground: oklch(0.19 0.02 70);
      --card: oklch(1 0 0);
      --muted: oklch(0.95 0.008 85);
      --muted-foreground: oklch(0.5 0.02 70);
      --primary: oklch(0.42 0.105 157);
      --primary-foreground: oklch(0.98 0.01 150);
      --border: oklch(0.88 0.012 80);
      --ring: oklch(0.52 0.1 157);
      --danger: oklch(0.56 0.21 28);
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --background: oklch(0.16 0.015 70);
        --foreground: oklch(0.94 0.008 85);
        --card: oklch(0.2 0.017 70);
        --muted: oklch(0.25 0.015 70);
        --muted-foreground: oklch(0.69 0.015 80);
        --primary: oklch(0.7 0.12 157);
        --primary-foreground: oklch(0.15 0.03 157);
        --border: oklch(0.31 0.015 70);
        --ring: oklch(0.65 0.1 157);
        --danger: oklch(0.65 0.2 28);
      }
    }
    * { box-sizing: border-box; }
    body {
      align-items: center;
      background: var(--background);
      color: var(--foreground);
      display: flex;
      font-family: Inter, ui-sans-serif, system-ui, sans-serif;
      justify-content: center;
      margin: 0;
      min-height: 100vh;
      padding: 24px;
    }
    main { max-width: 480px; width: 100%; }
    .brand { align-items: center; display: flex; gap: 12px; margin: 0 0 28px 8px; }
    .brand-mark {
      align-items: center;
      background: var(--primary);
      border-radius: 12px;
      color: var(--primary-foreground);
      display: flex;
      font-size: 18px;
      font-weight: 800;
      height: 40px;
      justify-content: center;
      width: 40px;
    }
    .brand strong, .brand span { display: block; }
    .brand strong { font-size: 15px; }
    .brand span { color: var(--muted-foreground); font-size: 12px; margin-top: 1px; }
    .card { background: var(--card); border: 1px solid var(--border); border-radius: 18px; box-shadow: 0 18px 45px oklch(0.19 0.02 70 / 0.12); overflow: hidden; }
    .header { border-bottom: 1px solid var(--border); padding: 28px 28px 24px; }
    .eyebrow { color: var(--primary); font-size: 12px; font-weight: 700; letter-spacing: 0.08em; margin: 0 0 8px; text-transform: uppercase; }
    h1 { font-size: 24px; letter-spacing: -0.03em; line-height: 1.2; margin: 0; }
    .lead { color: var(--muted-foreground); font-size: 14px; line-height: 1.55; margin: 12px 0 0; }
    .content { padding: 24px 28px 28px; }
    .client { background: var(--muted); border: 1px solid var(--border); border-radius: 12px; margin: 0 0 20px; padding: 14px 16px; }
    .client-label { color: var(--muted-foreground); display: block; font-size: 12px; margin-bottom: 4px; }
    .client-id { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 13px; overflow-wrap: anywhere; }
    h2 { font-size: 14px; margin: 0 0 10px; }
    ul { display: grid; gap: 8px; list-style: none; margin: 0; padding: 0; }
    li { align-items: flex-start; background: var(--muted); border: 1px solid var(--border); border-radius: 10px; display: flex; font-size: 14px; gap: 10px; line-height: 1.4; padding: 12px; }
    .check { align-items: center; background: var(--primary); border-radius: 50%; color: var(--primary-foreground); display: inline-flex; flex: 0 0 auto; font-size: 11px; font-weight: 800; height: 18px; justify-content: center; margin-top: 1px; width: 18px; }
    .notice { color: var(--muted-foreground); font-size: 12px; line-height: 1.5; margin: 20px 0 0; }
    form { display: grid; gap: 10px; margin-top: 24px; }
    button { border-radius: 10px; cursor: pointer; font: inherit; font-size: 14px; font-weight: 650; min-height: 44px; padding: 0 16px; transition: background 160ms ease, border-color 160ms ease, transform 160ms ease; }
    button:focus-visible { outline: 3px solid var(--ring); outline-offset: 2px; }
    button:hover { transform: translateY(-1px); }
    .allow { background: var(--primary); border: 1px solid var(--primary); color: var(--primary-foreground); }
    .deny { background: transparent; border: 1px solid var(--border); color: var(--foreground); }
    .deny:hover { border-color: var(--danger); color: var(--danger); }
    @media (max-width: 480px) {
      body { align-items: flex-start; padding: 16px; }
      .brand { margin-bottom: 20px; }
      .header, .content { padding-left: 20px; padding-right: 20px; }
      h1 { font-size: 22px; }
    }
  </style>
</head>
<body>
  <main>
    <div class="brand" aria-label="Girdra">
      <div class="brand-mark" aria-hidden="true">H</div>
      <div><strong>Girdra</strong><span>Pilotage des achats</span></div>
    </div>
    <section class="card" aria-labelledby="title">
      <header class="header">
        <p class="eyebrow">Connexion MCP sécurisée</p>
        <h1 id="title">Autoriser l’accès à Girdra</h1>
        <p class="lead">Vérifiez les accès demandés avant de connecter cette application à vos données Girdra.</p>
      </header>
      <div class="content">
        <div class="client">
          <span class="client-label">Application cliente</span>
          <strong class="client-id">{{.Client}}</strong>
        </div>
        <h2>Cette application pourra :</h2>
        <ul>{{range .Scopes}}<li><span class="check" aria-hidden="true">✓</span><span>{{if eq . "girdra.read"}}Consulter vos données Girdra{{else if eq . "girdra.write"}}Créer et modifier vos données Girdra{{else}}Maintenir la connexion sans vous redemander votre accord{{end}}</span></li>{{end}}</ul>
        <p class="notice">Vous pouvez refuser sans modifier vos données. Les accès peuvent être révoqués depuis l’application cliente.</p>
        <form method="post">
          <input type="hidden" name="csrf" value="{{.CSRF}}">
          <button class="allow" name="decision" value="allow" type="submit">Autoriser l’accès</button>
          <button class="deny" name="decision" value="deny" type="submit">Refuser</button>
        </form>
      </div>
    </section>
  </main>
</body>
</html>`))
