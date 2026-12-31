package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/credentialgrant"
	"girdra.dev/girdra/internal/oidcprovider"
	"girdra.dev/girdra/internal/platform/auth"
	"github.com/gin-gonic/gin"
)

const grantConsentClientID = "house:credential-grant-consent"

var (
	credentialIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,512}$`)
	oidcStatePattern    = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
)

type credentialGrantRequestInput struct {
	RequestedClaims      []string `json:"requestedClaims"`
	RequestedScopes      []string `json:"requestedScopes"`
	RequestedActions     []string `json:"requestedActions"`
	RequestedTTLSeconds  int64    `json:"requestedTtlSeconds"`
	CredentialID         string   `json:"credentialId"`
	CredentialThumbprint string   `json:"credentialThumbprint"`
	RPID                 string   `json:"rpId"`
	RedirectURI          string   `json:"redirectUri"`
	State                string   `json:"state"`
}

func (h *Handler) createCredentialGrantRequest(c *gin.Context) {
	if h.credentialGrants == nil {
		credentialGrantUnavailable(c)

		return
	}

	var in credentialGrantRequestInput

	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&in); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		credentialGrantInvalid(c)

		return
	}

	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		credentialGrantUnauthorized(c)

		return
	}

	access, err := h.oidcProvider.ValidateApplicationAccessToken(
		c.Request.Context(), parts[1], h.oidcIssuer(c),
	)
	if err != nil {
		credentialGrantUnauthorized(c)

		return
	}

	client, err := h.applications.Get(c.Request.Context(), access.Audience)

	policy, policyErr := h.CredentialGrantPolicy(c.Request.Context(), access.Audience)
	if err != nil || policyErr != nil || client.ID != "app:"+access.Audience || client.ArchivedAt != nil ||
		!slices.Contains(client.RedirectURIs, in.RedirectURI) ||
		!credentialIDPattern.MatchString(in.CredentialID) ||
		!validCredentialThumbprint(in.CredentialThumbprint) ||
		!validCredentialGrantRPID(in.RPID) ||
		!slices.Contains(policy.AllowedRPIDs, in.RPID) ||
		len(in.State) < 16 || len(in.State) > 1024 ||
		!oidcStatePattern.MatchString(in.State) || in.RequestedTTLSeconds <= 0 ||
		!validRequestedCredentialValues(client.Key, policy, access,
			in.RequestedClaims, in.RequestedScopes, in.RequestedActions) {
		credentialGrantInvalid(c)

		return
	}

	effectiveTTL := in.RequestedTTLSeconds
	if effectiveTTL > int64(policy.MaxTTL/time.Second) {
		effectiveTTL = int64(policy.MaxTTL / time.Second)
	}

	now := time.Now().UTC()
	request := credentialgrant.Request{
		ID: uuid.NewV7().String(), ClientKey: client.Key, Subject: access.Subject,
		Email: access.AccountEmail, SessionID: access.SessionID,
		RequestedClaims:     append([]string{}, in.RequestedClaims...),
		RequestedScopes:     append([]string{}, in.RequestedScopes...),
		RequestedActions:    append([]string{}, in.RequestedActions...),
		RequestedTTLSeconds: in.RequestedTTLSeconds,
		AllowedTTLSeconds:   effectiveTTL,
		CredentialID:        in.CredentialID, CredentialThumbprint: in.CredentialThumbprint,
		RPID:        in.RPID,
		RedirectURI: in.RedirectURI, State: in.State,
		PolicyVersion: policy.Version,
		CreatedAt:     now, ExpiresAt: now.Add(credentialgrant.RequestLifetime),
	}
	slices.Sort(request.RequestedClaims)
	slices.Sort(request.RequestedScopes)
	slices.Sort(request.RequestedActions)

	if !h.auditOIDC(c, access.Subject, client.Key, "started") {
		credentialGrantUnavailable(c)

		return
	}

	if err = h.credentialGrants.CreateRequest(c.Request.Context(), request); err != nil {
		_ = h.auditOIDC(c, access.Subject, client.Key, "failure")
		credentialGrantUnavailable(c)

		return
	}

	_ = h.auditOIDC(c, access.Subject, client.Key, "success")
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{
		"requestId":                request.ID,
		"consentUrl":               h.oidcIssuer(c) + "/oauth/oidc/credential-grants/consent/" + request.ID,
		"expiresAt":                request.ExpiresAt,
		"effectiveLifetimeSeconds": request.AllowedTTLSeconds,
	})
}

func validRequestedCredentialValues(
	clientKey string,
	policy oidcprovider.CredentialGrantPolicy,
	access oidcprovider.Claims,
	claims, scopes, actions []string,
) bool {
	if len(claims) > 64 || len(scopes) > 64 || len(actions) == 0 || len(actions) > 64 ||
		len(claims)+len(scopes) == 0 || !slices.Contains(actions, "credential.bind") ||
		!validPolicyRequestValues(claims, policy.AllowedClaims) ||
		!validPolicyRequestValues(scopes, policy.AllowedScopes) ||
		!validPolicyRequestValues(actions, policy.AllowedActions) {
		return false
	}

	for _, claim := range claims {
		switch claim {
		case "roles":
			if len(access.Roles) == 0 {
				return false
			}
		case "apps":
			if !strings.Contains(" "+access.Scope+" ", " apps ") ||
				!slices.Contains(access.Apps, clientKey) {
				return false
			}
		default:
			return false
		}
	}

	for _, scope := range scopes {
		if !strings.Contains(" "+access.Scope+" ", " "+scope+" ") {
			return false
		}
	}

	return true
}

func validPolicyRequestValues(requested, allowed []string) bool {
	if len(requested) == 0 {
		return true
	}

	if len(requested) > 64 {
		return false
	}

	seen := make(map[string]bool, len(requested))
	for _, value := range requested {
		if value == "" || len(value) > 256 || strings.TrimSpace(value) != value ||
			strings.ContainsAny(value, "\r\n\t") || seen[value] ||
			!slices.Contains(allowed, value) {
			return false
		}

		seen[value] = true
	}

	return true
}

func validCredentialGrantRPID(value string) bool {
	if value == "" || len(value) > 253 || strings.TrimSpace(value) != value ||
		strings.ContainsAny(value, "/:@ \t\r\n") {
		return false
	}

	return true
}

func validCredentialThumbprint(value string) bool {
	if len(value) != 43 {
		return false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(value)

	return err == nil && len(decoded) == sha256.Size
}

func (h *Handler) credentialGrantConsentGET(c *gin.Context) {
	request, err := h.pendingCredentialGrant(c, c.Param("requestId"))
	if err != nil {
		credentialGrantConsentError(c)

		return
	}

	client, err := h.applications.Get(c.Request.Context(), request.ClientKey)
	if err != nil {
		credentialGrantConsentError(c)

		return
	}

	csrf, err := h.sessions.StartConsent(c, auth.ConsentTransaction{
		ClientID: grantConsentClientID,
		State:    request.ID,
	})
	if err != nil {
		credentialGrantUnavailable(c)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "text/html; charset=utf-8")
	_ = credentialGrantConsentPage.Execute(c.Writer, map[string]any{
		"Application":       client.Name,
		"Claims":            request.RequestedClaims,
		oauthTemplateScopes: request.RequestedScopes,
		"Actions":           request.RequestedActions,
		"RPID":              request.RPID,
		"CredentialID":      request.CredentialID,
		"Lifetime":          request.AllowedTTLSeconds,
		oauthTemplateCSRF:   csrf,
	})
}

func (h *Handler) credentialGrantConsentPOST(c *gin.Context) {
	tx, err := h.sessions.ConsumeConsent(c, c.PostForm("csrf"))

	requestID := c.Param("requestId")
	if err != nil || tx.ClientID != grantConsentClientID || tx.State != requestID {
		credentialGrantConsentError(c)

		return
	}

	request, err := h.pendingCredentialGrant(c, requestID)

	person, authenticated := actor.From(c.Request.Context())
	if err != nil || !authenticated || consentSubject(person) != request.Subject {
		credentialGrantConsentError(c)

		return
	}

	if !h.auditOIDC(c, request.Subject, request.ClientKey, "started") {
		credentialGrantUnavailable(c)

		return
	}

	policy, err := h.CredentialGrantPolicy(c.Request.Context(), request.ClientKey)
	if err != nil || policy.Version != request.PolicyVersion ||
		policy.MaxTTL <= 0 {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	if err = h.oidcProvider.ValidateCredentialGrantSession(
		c.Request.Context(), request.SessionID, request.Subject, request.ClientKey,
	); err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	redirect, err := url.Parse(request.RedirectURI)
	if err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	if c.PostForm("decision") != oauthDecisionAllow {
		if err = h.credentialGrants.DenyRequest(
			c.Request.Context(), request.ID, time.Now().UTC(),
		); err != nil {
			_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
			credentialGrantConsentError(c)

			return
		}

		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		oidcRedirectError(c, redirect, request.State, "access_denied")

		return
	}

	approvalCode, err := randomCredentialGrantCode()
	if err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	_, err = h.credentialGrants.ApproveRequest(
		c.Request.Context(), request.ID, hashCredentialGrantCode(approvalCode), time.Now().UTC(),
	)
	if err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	approved, err := h.credentialGrants.ConsumeApproval(
		c.Request.Context(), hashCredentialGrantCode(approvalCode), time.Now().UTC(),
	)
	if err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	token, err := h.oidcProvider.IssueCredentialGrantFromPolicy(
		c.Request.Context(), h.oidcIssuer(c),
		credentialGrantRequestFromPending(approved), h,
	)
	if err != nil {
		_ = h.auditOIDC(c, request.Subject, request.ClientKey, "failure")
		credentialGrantConsentError(c)

		return
	}

	_ = h.auditOIDC(c, request.Subject, request.ClientKey, "success")
	fragment := url.Values{}
	fragment.Set("credential_grant", token)
	fragment.Set("state", request.State)
	redirect.Fragment = fragment.Encode()

	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, redirect.String())
}

func (h *Handler) pendingCredentialGrant(
	c *gin.Context,
	id string,
) (credentialgrant.Request, error) {
	if h.credentialGrants == nil {
		return credentialgrant.Request{}, credentialgrant.ErrNotFound
	}

	request, err := h.credentialGrants.GetRequest(c.Request.Context(), id)
	if err != nil || request.ApprovedAt != nil || request.DeniedAt != nil ||
		request.ApprovalConsumedAt != nil || !request.ExpiresAt.After(time.Now().UTC()) {
		return credentialgrant.Request{}, credentialgrant.ErrNotFound
	}

	person, ok := actor.From(c.Request.Context())
	if !ok || consentSubject(person) != request.Subject {
		return credentialgrant.Request{}, credentialgrant.ErrNotFound
	}

	return request, nil
}

func consentSubject(person actor.Actor) string {
	if person.Role == actor.RoleOwner {
		return "owner:" + strings.ToLower(strings.TrimSpace(person.Email))
	}

	return strings.TrimSpace(person.MemberID)
}

func randomCredentialGrantCode() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashCredentialGrantCode(code string) string {
	digest := sha256.Sum256([]byte(code))

	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func credentialGrantUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyError: oauthErrorInvalidToken})
}

func credentialGrantInvalid(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyError: oauthErrorInvalidRequest})
}

func credentialGrantUnavailable(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{keyError: "credential_grant_unavailable"})
}

func credentialGrantConsentError(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyError: oauthErrorInvalidRequest})
}

var credentialGrantConsentPage = template.Must(template.New("credential-grant-consent").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Autoriser un credential</title></head>
<body><main><h1>Autoriser un moyen d’authentification applicatif</h1>
<p>L’application <strong>{{.Application}}</strong> demande à associer un credential à votre compte.</p>
<p>RP ID : {{.RPID}}</p><p>Credential : {{.CredentialID}}</p>
<p>Claims : {{range $i, $claim := .Claims}}{{if $i}}, {{end}}{{$claim}}{{end}}</p>
<p>Scopes : {{range $i, $scope := .Scopes}}{{if $i}}, {{end}}{{$scope}}{{end}}</p>
<p>Actions : {{range $i, $action := .Actions}}{{if $i}}, {{end}}{{$action}}{{end}}</p>
<p>Durée maximale accordée : {{.Lifetime}} secondes. Girdra ne crée ni ne reçoit votre clé privée.</p>
<form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}">
<button type="submit" name="decision" value="allow">Autoriser</button>
<button type="submit" name="decision" value="deny">Refuser</button></form></main></body></html>`))
