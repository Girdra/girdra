package oauth

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/oidcclient"
	"girdra.dev/girdra/internal/oidcprovider"
	"girdra.dev/girdra/internal/platform/auth"
	"github.com/gin-gonic/gin"
)

type oidcRateWindow struct {
	started time.Time
	count   int
}

type oidcRateLimiter struct {
	mu       sync.Mutex
	windows  map[string]oidcRateWindow
	requests uint64
	now      func() time.Time
}

func newOIDCRateLimiter() *oidcRateLimiter {
	return &oidcRateLimiter{
		windows: make(map[string]oidcRateWindow),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (l *oidcRateLimiter) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()

	window := l.windows[key]
	if window.started.IsZero() || !now.Before(window.started.Add(time.Minute)) {
		window = oidcRateWindow{started: now}
	}

	if window.count >= limit {
		l.windows[key] = window

		return false
	}

	window.count++
	l.windows[key] = window

	l.requests++
	if l.requests%256 == 0 {
		for candidate, existing := range l.windows {
			if !now.Before(existing.started.Add(time.Minute)) {
				delete(l.windows, candidate)
			}
		}
	}

	return true
}

func (h *Handler) oidcRateLimit(operation string, limit int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.oidcRate == nil ||
			!h.oidcRate.allow(operation+"\x00"+c.ClientIP(), limit) {
			c.Header("Retry-After", "60")
			c.Header("Cache-Control", "no-store")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{keyError: "slow_down"})

			return
		}

		c.Next()
	}
}

func (h *Handler) oidcEnabled(c *gin.Context) {
	snapshot := h.runtime.Current()
	if snapshot == nil || snapshot.State.SetupRequired || h.oidcProvider == nil ||
		h.applications == nil || snapshot.State.Settings.AppDomain == "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oidcUnavailable})

		return
	}

	issuer := h.oidcProvider.Issuer()

	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" ||
		parsed.Fragment != "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oidcUnavailable})

		return
	}

	if err = h.oidcProvider.Ready(c.Request.Context()); err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oidcUnavailable})

		return
	}

	if c.Request.Method == http.MethodPost {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	}

	c.Set("oidc_issuer", issuer)
	c.Next()
}

func (h *Handler) oidcIssuer(c *gin.Context) string {
	value, _ := c.Get("oidc_issuer")
	issuer, _ := value.(string)

	return issuer
}

type oidcAuthorizationRequest struct {
	ClientID, RedirectURI, State, Nonce, Challenge, Method, Scope string
}

func readOIDCAuthorizationRequest(c *gin.Context) oidcAuthorizationRequest {
	return oidcAuthorizationRequest{
		ClientID: c.Query("client_id"), RedirectURI: c.Query("redirect_uri"),
		State: c.Query("state"), Nonce: c.Query("nonce"),
		Challenge: c.Query("code_challenge"), Method: c.Query("code_challenge_method"),
		Scope: c.Query("scope"),
	}
}

func (h *Handler) oidcAuthorizeGET(c *gin.Context) {
	request := readOIDCAuthorizationRequest(c)

	person, ok := actor.From(c.Request.Context())
	if !ok || c.Query("response_type") != oidcResponseTypeCode ||
		len(request.State) > 1024 {
		oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Requête d’autorisation invalide.")

		return
	}

	client, scopes, err := h.oidcProvider.ValidateAuthorization(
		c.Request.Context(), request.ClientID, request.RedirectURI,
		request.Challenge, request.Method, request.Scope, person,
	)
	if errors.Is(err, oidcprovider.ErrDenied) {
		if !h.auditOIDC(
			c, person.Email,
			strings.TrimPrefix(request.ClientID, "app:"), "failure",
		) {
			oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le journal de sécurité est indisponible.")

			return
		}

		h.oidcAccessDenied(c, request.ClientID, person)

		return
	}

	if err != nil || request.Nonce == "" || len(request.Nonce) > 1024 {
		oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Requête d’autorisation invalide.")

		return
	}

	csrf, err := h.sessions.StartConsent(c, auth.ConsentTransaction{
		ClientID: request.ClientID, RedirectURI: request.RedirectURI,
		State: request.State, Challenge: request.Challenge, Method: request.Method,
		Scope: strings.Join(scopes, " "), Nonce: request.Nonce,
	})
	if err != nil {
		oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le consentement est indisponible.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "text/html; charset=utf-8")
	_ = oidcConsent.Execute(c.Writer, map[string]any{
		"Client": client.Name, oauthTemplateScopes: scopes, oauthTemplateCSRF: csrf,
	})
}

func (h *Handler) oidcAuthorizePOST(c *gin.Context) {
	tx, err := h.sessions.ConsumeConsent(c, c.PostForm("csrf"))
	if err != nil || !strings.HasPrefix(tx.ClientID, "app:") {
		oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Transaction de consentement invalide.")

		return
	}

	request := oidcAuthorizationRequest{
		ClientID: tx.ClientID, RedirectURI: tx.RedirectURI, State: tx.State,
		Nonce: tx.Nonce, Challenge: tx.Challenge, Method: tx.Method, Scope: tx.Scope,
	}

	destination, err := url.Parse(request.RedirectURI)
	if err != nil {
		oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "URI de redirection invalide.")

		return
	}

	if c.PostForm("decision") != oauthDecisionAllow {
		person, _ := actor.From(c.Request.Context())

		appKey := strings.TrimPrefix(request.ClientID, "app:")
		if !h.auditOIDC(c, person.Email, appKey, "started") ||
			!h.auditOIDC(c, person.Email, appKey, "failure") {
			oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le journal de sécurité est indisponible.")

			return
		}

		oidcRedirectError(c, destination, request.State, "access_denied")

		return
	}

	person, ok := actor.From(c.Request.Context())
	if !ok {
		oauthError(c, http.StatusUnauthorized, "login_required", "Connexion requise.")

		return
	}

	client, scopes, err := h.oidcProvider.ValidateAuthorization(
		c.Request.Context(), request.ClientID, request.RedirectURI,
		request.Challenge, request.Method, request.Scope, person,
	)
	if errors.Is(err, oidcprovider.ErrDenied) {
		if !h.auditOIDC(
			c, person.Email,
			strings.TrimPrefix(request.ClientID, "app:"), "failure",
		) {
			oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le journal de sécurité est indisponible.")

			return
		}

		h.oidcAccessDenied(c, request.ClientID, person)

		return
	}

	if err != nil {
		oidcRedirectError(c, destination, request.State, oauthErrorInvalidRequest)

		return
	}

	if !h.auditOIDC(c, person.Email, client.Key, "started") {
		oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le journal de sécurité est indisponible.")

		return
	}

	code, err := h.oidcProvider.Authorize(
		c.Request.Context(), request.ClientID, request.RedirectURI,
		request.Challenge, request.Nonce, person, scopes, oidcDeviceCategory(c.Request.UserAgent()),
	)
	if err != nil {
		_ = h.auditOIDC(c, person.Email, client.Key, "failure")
		oidcRedirectError(c, destination, request.State, oauthErrorServer)

		return
	}

	_ = h.auditOIDC(c, person.Email, client.Key, "success")

	query := destination.Query()
	query.Set(oauthCodeParameter, code)

	if request.State != "" {
		query.Set("state", request.State)
	}

	destination.RawQuery = query.Encode()
	c.Redirect(http.StatusFound, destination.String())
}

func (h *Handler) oidcToken(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		oauthError(
			c,
			http.StatusBadRequest,
			oauthErrorInvalidRequest,
			"Les paramètres de jeton doivent être envoyés dans le corps.",
		)

		return
	}

	if err := c.Request.ParseForm(); err != nil {
		oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Requête de jeton invalide.")

		return
	}

	clientID := c.PostForm("client_id")
	if !h.auditOIDCClient(c, "oidc.token.issue", clientID, "started") {
		oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Le journal de sécurité est indisponible.")

		return
	}

	var (
		pair oidcprovider.TokenPair
		err  error
	)

	switch c.PostForm("grant_type") {
	case "authorization_code":
		pair, err = h.oidcProvider.ExchangeCode(
			c.Request.Context(), c.PostForm(oauthCodeParameter), clientID,
			c.PostForm("redirect_uri"), c.PostForm("code_verifier"),
		)
	case "refresh_token":
		pair, err = h.oidcProvider.Refresh(
			c.Request.Context(), c.PostForm("refresh_token"), clientID,
		)
	default:
		err = oidcprovider.ErrInvalidGrant
	}

	if err != nil {
		_ = h.auditOIDCClient(c, "oidc.token.issue", clientID, "failure")
		oauthError(c, http.StatusBadRequest, "invalid_grant", "Autorisation invalide ou expirée.")

		return
	}

	_ = h.auditOIDCClient(c, "oidc.token.issue", clientID, "success")

	response := gin.H{
		"access_token": pair.AccessToken, "id_token": pair.IDToken,
		"token_type": "Bearer", "expires_in": pair.ExpiresIn, "scope": pair.Scope,
	}
	if pair.RefreshToken != "" {
		response["refresh_token"] = pair.RefreshToken
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, response)
}

func oidcDeviceCategory(userAgent string) string {
	userAgent = strings.ToLower(userAgent)
	switch {
	case strings.Contains(userAgent, "ipad"), strings.Contains(userAgent, "tablet"):
		return "tablette"
	case strings.Contains(userAgent, "mobile"), strings.Contains(userAgent, "iphone"),
		strings.Contains(userAgent, "android"):
		return "mobile"
	default:
		return "navigateur"
	}
}

func (h *Handler) oidcUserInfo(c *gin.Context) {
	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: oauthErrorInvalidToken})

		return
	}

	claims, err := h.oidcProvider.UserInfo(c.Request.Context(), parts[1], h.oidcIssuer(c))
	if err != nil {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: oauthErrorInvalidToken})

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, claims)
}

func (h *Handler) oidcRevocations(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	clientKey, subject, ok := h.grantCapability(c)
	if !ok {
		return
	}

	cursor := int64(0)

	if raw := c.Query("cursor"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 0 {
			oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Curseur invalide.")

			return
		}

		cursor = parsed
	}

	limit := 50

	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			oauthError(c, http.StatusBadRequest, oauthErrorInvalidRequest, "Limite invalide.")

			return
		}

		limit = parsed
	}

	page, err := h.oidcProvider.Revocations(c.Request.Context(), clientKey, subject, cursor, limit)
	if err != nil {
		oauthError(c, http.StatusServiceUnavailable, oauthErrorServer, "Réconciliation indisponible.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, page)
}

func (h *Handler) oidcRevocationAck(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	clientKey, subject, ok := h.grantCapability(c)
	if !ok {
		return
	}

	err := h.oidcProvider.AcknowledgeRevocation(
		c.Request.Context(), clientKey, subject, c.Param("eventId"),
	)
	if err != nil {
		// Do not reveal whether another application owns this event ID.
		oauthError(c, http.StatusNotFound, oauthErrorInvalidRequest, "Événement introuvable.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusNoContent)
}

func (h *Handler) grantCapability(c *gin.Context) (string, string, bool) {
	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: "invalid_token"})

		return "", "", false
	}

	clientKey, subject, _, err := h.oidcProvider.VerifyGrantCapability(
		c.Request.Context(), parts[1], h.oidcIssuer(c),
	)
	if err != nil {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: "invalid_token"})

		return "", "", false
	}

	return clientKey, subject, true
}

type revokeOIDCGrantRequest struct {
	Subject string `json:"subject"`
}

func (h *Handler) revokeOIDCGrant(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	person, ok := actor.From(c.Request.Context())
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: "login_required"})

		return
	}

	clientKey, grantID := c.Param("clientKey"), c.Param("grantId")
	if clientKey == "" || grantID == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyError: oauthErrorInvalidRequest})

		return
	}

	if h.oidcProvider == nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: "oidc_unavailable"})

		return
	}

	targetSubject := person.MemberID
	if person.Role == actor.RoleOwner {
		targetSubject = "owner:" + strings.ToLower(person.Email)
	}

	var request revokeOIDCGrantRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&request); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyError: oauthErrorInvalidRequest})

			return
		}
	}

	if person.IsAdmin() {
		if request.Subject != "" {
			targetSubject = request.Subject
		}
	} else {
		if request.Subject != "" || !oidcclient.CanAccess(person.Role, person.Apps, clientKey) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyError: "access_denied"})

			return
		}
	}

	if !h.auditOIDC(c, person.Email, clientKey, "started") {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oauthErrorServer})

		return
	}

	_, err := h.oidcProvider.RevokeCredential(c.Request.Context(), clientKey, targetSubject, grantID)
	if err != nil {
		_ = h.auditOIDC(c, person.Email, clientKey, "failure")
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyError: oauthErrorInvalidRequest})

		return
	}

	if !h.auditOIDC(c, person.Email, clientKey, "success") {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: oauthErrorServer})

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusNoContent)
}

func (h *Handler) oidcRevoke(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		c.Status(http.StatusBadRequest)

		return
	}

	if err := c.Request.ParseForm(); err != nil {
		c.Status(http.StatusOK)

		return
	}

	clientID := c.PostForm("client_id")
	auditReady := h.auditOIDCClient(c, "oidc.token.revoke", clientID, "started")

	err := h.oidcProvider.Revoke(c.Request.Context(), c.PostForm("token"), clientID)
	if !auditReady {
		c.AbortWithStatusJSON(
			http.StatusServiceUnavailable,
			gin.H{keyError: oauthErrorServer, "error_description": "Le journal de sécurité est indisponible."},
		)

		return
	}

	outcome := "success"
	if err != nil {
		outcome = "failure"
	}

	if auditReady {
		_ = h.auditOIDCClient(c, "oidc.token.revoke", clientID, outcome)
	}

	c.Status(http.StatusOK)
}

func (h *Handler) oidcAccessDenied(c *gin.Context, clientID string, person actor.Actor) {
	name := "cette application"

	if strings.HasPrefix(clientID, "app:") {
		if client, err := h.applications.Get(c.Request.Context(), strings.TrimPrefix(clientID, "app:")); err == nil {
			name = client.Name
		}
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "text/html; charset=utf-8")
	_ = oidcDenied.Execute(c.Writer, map[string]string{
		"Name": name, "Actor": person.Name,
	})
}

func (h *Handler) auditOIDC(c *gin.Context, email, appKey, outcome string) bool {
	if h.securityAudit == nil {
		return false
	}

	snapshot := h.runtime.Current()
	if snapshot == nil {
		return false
	}

	owner := strings.ToLower(strings.TrimSpace(snapshot.State.Settings.AllowedGoogleEmail))
	if snapshot.State.Settings.AuthDisabled {
		owner = oidcDevelopmentEmail
	}

	return h.securityAudit.Record(
		c.Request.Context(), owner, email, "oidc.authorization", "oidc:"+appKey, outcome,
	) == nil
}

func (h *Handler) auditOIDCClient(c *gin.Context, action, clientID, outcome string) bool {
	if h.securityAudit == nil {
		return false
	}

	snapshot := h.runtime.Current()
	if snapshot == nil {
		return false
	}

	appKey := strings.TrimPrefix(clientID, "app:")
	if !strings.HasPrefix(clientID, "app:") || len(appKey) > 80 {
		appKey = "unknown"
	}

	return h.securityAudit.Record(
		c.Request.Context(),
		snapshot.State.Settings.AllowedGoogleEmail,
		"client:"+appKey,
		action,
		"oidc-app:"+appKey,
		outcome,
	) == nil
}

func oidcRedirectError(c *gin.Context, destination *url.URL, state, code string) {
	query := destination.Query()
	query.Set("error", code)

	if state != "" {
		query.Set("state", state)
	}

	destination.RawQuery = query.Encode()
	c.Redirect(http.StatusFound, destination.String())
}

var oidcConsent = template.Must(template.New("oidc-consent").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Autoriser {{.Client}}</title></head>
<body><main><h1>Autoriser {{.Client}}</h1><p>Cette application demande l’accès suivant :</p>
<ul>{{range .Scopes}}<li>{{.}}</li>{{end}}</ul>
<form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}">
<button type="submit" name="decision" value="allow">Autoriser l’accès</button>
<button type="submit" name="decision" value="deny">Refuser</button></form></main></body></html>`))

var oidcDenied = template.Must(template.New("oidc-denied").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Accès refusé</title></head>
<body><main><h1>Accès non autorisé</h1><p>Votre compte n’a pas accès à {{.Name}}.</p></main></body></html>`))

// Bound public registration traffic globally before allocating per-IP windows.
func (h *Handler) registrationRateLimit(c *gin.Context) {
	if h.oidcRate == nil || !h.oidcRate.allow("mcp-register-global", 30) {
		c.Header("Retry-After", "60")
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{keyError: "slow_down"})

		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	c.Next()
}
