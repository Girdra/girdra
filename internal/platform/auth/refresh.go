package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"github.com/NyeKo-ItL/jwt"
	"github.com/gin-gonic/gin"
)

const (
	refreshCookie       = "girdra_refresh"
	refreshTokenTTL     = 90 * 24 * time.Hour
	accessTokenTTL      = 15 * time.Minute
	accessTokenIssuer   = "girdra-api"
	accessTokenAudience = "girdra-web"
	keyDetail           = "detail"
)

type RefreshTokenRecord struct {
	ID               string
	FamilyID         string
	UserEmail        string
	UserName         string
	UserPicture      string
	TokenHash        string
	IssuedAt         time.Time
	LastUsedAt       time.Time
	ExpiresAt        time.Time
	AuthGeneration   *uint64
	RevokedAt        *time.Time
	ReplacedBy       string
	Device           string
	ApproxIP         string
	DeviceKey        string
	SessionStartedAt time.Time
	AuthenticatedAt  time.Time
}

type ActiveSession struct {
	FamilyID    string    `json:"id"`
	Device      string    `json:"device"`
	Application string    `json:"application,omitempty"`
	ApproxIP    string    `json:"approxIp,omitempty"`
	IssuedAt    time.Time `json:"issuedAt"`
	LastUsedAt  time.Time `json:"lastUsedAt"`
}

// OIDCSessionDirectory exposes application sessions in the same security
// screen as browser sessions, without coupling auth to the OIDC repository.
type OIDCSessionDirectory interface {
	ListAccountSessions(context.Context, string, time.Time) ([]ActiveSession, error)
	RevokeAccountSession(context.Context, string, string, time.Time) error
}

type SessionMetadata struct {
	Device           string
	ApproxIP         string
	DeviceKey        string
	SessionStartedAt time.Time
	AuthenticatedAt  time.Time
}

// SessionRepository exposes metadata only, never refresh-token material.
type SessionRepository interface {
	ListActiveSessions(context.Context, string, time.Time) ([]ActiveSession, error)
	RevokeSession(context.Context, string, string, time.Time) error
	KnownDevice(context.Context, string, string) (bool, error)
}

type RefreshTokenRepository interface {
	Create(context.Context, RefreshTokenRecord) error
	FindByHash(context.Context, string) (RefreshTokenRecord, error)
	Consume(context.Context, RefreshTokenRecord, time.Time) error
	RevokeToken(context.Context, string, time.Time) error
	RevokeFamily(context.Context, string, time.Time) error
	RevokeAll(context.Context, string, time.Time) error
}

type accessClaims struct {
	jwt.RegisteredClaims

	Email   string   `json:"email"`
	Name    string   `json:"name,omitempty"`
	Picture string   `json:"picture,omitempty"`
	Scope   []string `json:"scope"`
}

type scopesContextKey struct{}

const (
	scopeRead  = "girdra.read"
	scopeWrite = "girdra.write"
)

func WithScopes(ctx context.Context, scopes []string) context.Context {
	return context.WithValue(ctx, scopesContextKey{}, append([]string(nil), scopes...))
}

func HasScope(ctx context.Context, scope string) bool {
	scopes, _ := ctx.Value(scopesContextKey{}).([]string)
	for _, value := range scopes {
		if value == scope || value == scopeWrite && scope == scopeRead {
			return true
		}
	}

	return false
}

type refreshOutput struct {
	AccessToken string    `json:"accessToken"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// issueRefreshToken creates a single-use opaque token. The clear value is only returned
// to the caller so it can be written into an HttpOnly cookie; MongoDB receives its hash.
func (m *Manager) issueRefreshToken(
	ctx context.Context,
	email, name, picture, familyID string,
	now, expiresAt time.Time,
) (string, error) {
	return m.issueRefreshTokenWithMetadata(
		ctx, email, name, picture, familyID, now, expiresAt, nil, SessionMetadata{},
	)
}

func (m *Manager) issueRefreshTokenWithMetadata(
	ctx context.Context,
	email, name, picture, familyID string,
	now, expiresAt time.Time,
	generation *uint64,
	session SessionMetadata,
) (string, error) {
	if m.refreshRepository == nil {
		return "", errors.New("refresh token repository is not configured")
	}

	opaque, err := jwt.NewOpaqueToken()
	if err != nil {
		return "", err
	}

	if familyID == "" {
		familyID = uuid.NewV7().String()
	}

	if expiresAt.IsZero() {
		expiresAt = now.Add(refreshTokenTTL)
	}

	record := RefreshTokenRecord{
		ID:             uuid.NewV7().String(),
		FamilyID:       familyID,
		UserEmail:      strings.ToLower(email),
		UserName:       strings.TrimSpace(name),
		UserPicture:    strings.TrimSpace(picture),
		TokenHash:      opaque.Hash,
		IssuedAt:       now,
		LastUsedAt:     now,
		ExpiresAt:      expiresAt,
		AuthGeneration: generation,
	}
	record.Device = session.Device
	record.ApproxIP = session.ApproxIP
	record.DeviceKey = session.DeviceKey

	record.SessionStartedAt = session.SessionStartedAt
	if record.SessionStartedAt.IsZero() {
		record.SessionStartedAt = now
	}

	record.AuthenticatedAt = session.AuthenticatedAt
	if record.AuthenticatedAt.IsZero() {
		record.AuthenticatedAt = now
	}

	if err := m.refreshRepository.Create(ctx, record); err != nil {
		return "", err
	}

	return opaque.Raw, nil
}

func (m *Manager) accessToken(
	email, name, picture string,
	now time.Time,
) (string, time.Time, error) {
	runtime := m.runtime()
	if runtime == nil {
		return "", time.Time{}, errors.New("auth runtime unavailable")
	}

	expires := now.Add(accessTokenTTL)
	claims := accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    accessTokenIssuer,
			Audience:  jwt.Audience{accessTokenAudience},
			Subject:   strings.ToLower(email),
			IssuedAt:  jwt.NewNumericDate(now.Truncate(time.Second)),
			NotBefore: jwt.NewNumericDate(now.Truncate(time.Second)),
			ExpiresAt: jwt.NewNumericDate(expires.Truncate(time.Second)),
			ID:        uuid.NewV7().String(),
		},
		Email:   strings.ToLower(email),
		Name:    strings.TrimSpace(name),
		Picture: strings.TrimSpace(picture),
		Scope:   []string{"girdra.read", "girdra.write"},
	}

	signer, err := jwt.NewHMACSigner(
		jwt.HS256,
		jwtSigningKey(runtime.settings.SessionSecret),
	)
	if err != nil {
		return "", time.Time{}, err
	}

	token, err := jwt.Sign(claims, signer)
	if err != nil {
		return "", time.Time{}, err
	}

	return token, expires, nil
}

func jwtSigningKey(secret string) []byte {
	hash := hmac.New(sha256.New, []byte("girdra-access-jwt-v1"))
	_, _ = hash.Write([]byte(secret))

	return hash.Sum(nil)
}

func validateAccessToken(
	ctx context.Context,
	token, secret string,
	now time.Time,
) (accessClaims, error) {
	key := jwt.FromHMACSecret(jwtSigningKey(secret))

	var claims accessClaims

	err := jwt.Parse(
		ctx,
		token,
		&claims,
		jwt.StaticKeyProvider(key),
		jwt.WithAllowedAlgorithms(jwt.HS256),
		jwt.WithIssuer(accessTokenIssuer),
		jwt.WithAudience(accessTokenAudience),
		jwt.WithRequiredClaims("exp"),
		jwt.WithClock(func() time.Time { return now }),
	)
	if err != nil {
		return accessClaims{}, err
	}

	if claims.Email == "" {
		return accessClaims{}, errors.New("expired or invalid access token")
	}

	return claims, nil
}

func (m *Manager) refresh(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if runtime.settings.AuthDisabled {
		access, expires, err := m.accessToken(
			"development@local",
			"Développement",
			"",
			time.Now().UTC(),
		)
		if err != nil {
			serverError(c, err)

			return
		}

		c.JSON(
			http.StatusOK,
			refreshOutput{AccessToken: access, ExpiresAt: expires},
		)

		return
	}

	if m.refreshRepository == nil {
		c.AbortWithStatusJSON(
			http.StatusNotImplemented,
			gin.H{keyDetail: "Le renouvellement JWT n'est pas configuré."},
		)

		return
	}

	value, err := c.Cookie(runtime.cookieName(refreshCookie))
	if err != nil || value == "" {
		unauthorized(c)

		return
	}

	now := time.Now().UTC()

	current, err := m.refreshRepository.FindByHash(
		c.Request.Context(),
		jwt.HashOpaqueToken(value),
	)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			m.clearRefreshCookie(c)
			unauthorized(c)
		} else {
			serverError(c, err)
		}

		return
	}

	if current.RevokedAt != nil {
		unauthorized(c)

		return
	}

	if !now.Before(current.ExpiresAt) {
		m.clearRefreshCookie(c)
		unauthorized(c)

		return
	}

	newValue, err := m.issueRefreshTokenWithMetadata(
		c.Request.Context(),
		current.UserEmail,
		current.UserName,
		current.UserPicture,
		current.FamilyID,
		now,
		current.ExpiresAt,
		current.AuthGeneration,
		SessionMetadata{
			Device: current.Device, ApproxIP: current.ApproxIP,
			DeviceKey:        current.DeviceKey,
			SessionStartedAt: sessionStart(current),
			AuthenticatedAt:  current.AuthenticatedAt,
		},
	)
	if err != nil {
		serverError(c, err)

		return
	}

	newHash := jwt.HashOpaqueToken(newValue)
	if err := m.refreshRepository.Consume(c.Request.Context(), current, now); err != nil {
		// The CAS conflict may be a concurrent refresh; without a request
		// idempotency key, granting access here would also authorize a replay.
		// Fail closed but leave the winning request's rotated cookie usable.
		_ = m.refreshRepository.RevokeToken(c.Request.Context(), newHash, now)
		unauthorized(c)

		return
	}

	// Logout/revoke-all can race the rotation after the replacement record is
	// inserted. Only return access if the replacement still belongs to a live
	// refresh family.
	replacement, err := m.refreshRepository.FindByHash(c.Request.Context(), newHash)
	if err != nil || replacement.RevokedAt != nil || !now.Before(replacement.ExpiresAt) {
		unauthorized(c)

		return
	}

	access, expires, err := m.accessToken(
		current.UserEmail,
		current.UserName,
		current.UserPicture,
		now,
	)
	if err != nil {
		serverError(c, err)

		return
	}

	m.setRefreshCookie(
		c,
		newValue,
		int(time.Until(current.ExpiresAt).Seconds()),
	)
	c.Header("Cache-Control", "no-store")
	c.JSON(
		http.StatusOK,
		refreshOutput{AccessToken: access, ExpiresAt: expires},
	)
}

func (m *Manager) revokeAll(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	if m.refreshRepository != nil {
		value, err := c.Cookie(runtime.cookieName(refreshCookie))
		if err == nil && value != "" {
			if revokeErr := m.revokeRefreshUser(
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

func (m *Manager) activeSessions(c *gin.Context) {
	claims, ok := m.bearerClaims(c)

	runtime := m.runtime()
	// bearerClaims already admits only the owner and active members; each
	// person manages their own sessions.
	if !ok || runtime == nil {
		unauthorized(c)

		return
	}

	repository, ok := m.refreshRepository.(SessionRepository)
	if !ok {
		c.AbortWithStatusJSON(
			http.StatusNotImplemented,
			gin.H{keyDetail: "La gestion des sessions n'est pas configurée."},
		)

		return
	}

	sessions, err := repository.ListActiveSessions(c.Request.Context(), strings.ToLower(claims.Email), time.Now().UTC())
	if err != nil {
		serverError(c, err)

		return
	}

	if m.oidcSessions != nil {
		oidcSessions, listErr := m.oidcSessions.ListAccountSessions(
			c.Request.Context(), strings.ToLower(claims.Email), time.Now().UTC(),
		)
		if listErr != nil {
			serverError(c, listErr)

			return
		}

		sessions = append(sessions, oidcSessions...)
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

func (m *Manager) revokeSession(c *gin.Context) {
	claims, ok := m.bearerClaims(c)

	runtime := m.runtime()
	// bearerClaims already admits only the owner and active members; each
	// person manages their own sessions.
	if !ok || runtime == nil {
		unauthorized(c)

		return
	}

	repository, ok := m.refreshRepository.(SessionRepository)
	if !ok {
		c.AbortWithStatusJSON(
			http.StatusNotImplemented,
			gin.H{keyDetail: "La gestion des sessions n'est pas configurée."},
		)

		return
	}

	if m.securityAudit != nil {
		if err := m.securityAudit.Record(
			c.Request.Context(), strings.ToLower(claims.Email), "user",
			"session.revoke", "session-family", "started",
		); err != nil {
			c.AbortWithStatusJSON(
				http.StatusServiceUnavailable,
				gin.H{keyDetail: "La déconnexion est indisponible tant que le journal de sécurité ne répond pas."},
			)

			return
		}
	}

	sessionID := c.Param("id")
	if strings.HasPrefix(sessionID, "oidc:") {
		m.revokeOIDCAccountSession(c, strings.ToLower(claims.Email), strings.TrimPrefix(sessionID, "oidc:"))

		return
	}

	if err := repository.RevokeSession(
		c.Request.Context(),
		strings.ToLower(claims.Email),
		sessionID,
		time.Now().UTC(),
	); err != nil {
		if m.securityAudit != nil {
			_ = m.securityAudit.Record(
				c.Request.Context(), strings.ToLower(claims.Email), "user",
				"session.revoke", "session-family", "failure",
			)
		}

		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
		} else {
			serverError(c, err)
		}

		return
	}

	if m.securityAudit != nil {
		_ = m.securityAudit.Record(
			c.Request.Context(), strings.ToLower(claims.Email), "user",
			"session.revoke", "session-family", "success",
		)
	}

	c.Status(http.StatusNoContent)
}

func (m *Manager) revokeOIDCAccountSession(c *gin.Context, email, id string) {
	if m.oidcSessions == nil {
		c.Status(http.StatusNotFound)

		return
	}

	err := m.oidcSessions.RevokeAccountSession(c.Request.Context(), email, id, time.Now().UTC())
	if err != nil {
		if m.securityAudit != nil {
			_ = m.securityAudit.Record(
				c.Request.Context(), email, "user", "session.revoke", "oidc-session", "failure",
			)
		}

		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
		} else {
			serverError(c, err)
		}

		return
	}

	if m.securityAudit != nil {
		_ = m.securityAudit.Record(
			c.Request.Context(), email, "user", "session.revoke", "oidc-session", "success",
		)
	}

	c.Status(http.StatusNoContent)
}

func sessionMetadata(c *gin.Context, secret, deviceID string, trustedProxy bool) SessionMetadata {
	device := "Navigateur"

	agent := strings.ToLower(c.Request.UserAgent())
	switch {
	case strings.Contains(agent, "iphone") || strings.Contains(agent, "android"):
		device = "Mobile"
	case strings.Contains(agent, "ipad") || strings.Contains(agent, "tablet"):
		device = "Tablette"
	case strings.Contains(agent, "windows"):
		device = "Windows"
	case strings.Contains(agent, "macintosh") || strings.Contains(agent, "mac os"):
		device = "macOS"
	case strings.Contains(agent, "linux"):
		device = "Linux"
	}

	result := SessionMetadata{Device: device}
	fingerprint := hmac.New(sha256.New, []byte(secret))
	_, _ = fingerprint.Write([]byte("browser-device:" + deviceID))
	result.DeviceKey = hex.EncodeToString(fingerprint.Sum(nil))

	if addr, err := netip.ParseAddr(clientAddress(c, trustedProxy)); err == nil {
		if addr.Is4() {
			result.ApproxIP = netip.PrefixFrom(addr, 24).Masked().String()
		} else {
			result.ApproxIP = netip.PrefixFrom(addr, 48).Masked().String()
		}
	}

	return result
}

// clientAddress is the peer address or, with trustedProxy, the address reported by the web
// container. It is empty when unknown.
func clientAddress(c *gin.Context, trustedProxy bool) string {
	if trustedProxy {
		return c.ClientIP()
	}

	return c.RemoteIP()
}

func validDeviceID(value string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)

	return err == nil && len(raw) == 32
}

func sessionStart(record RefreshTokenRecord) time.Time {
	if !record.SessionStartedAt.IsZero() {
		return record.SessionStartedAt
	}

	return record.IssuedAt
}

func (m *Manager) revokeRefreshFamily(ctx context.Context, value string) error {
	record, err := m.refreshRepository.FindByHash(ctx, jwt.HashOpaqueToken(value))
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	return m.refreshRepository.RevokeFamily(ctx, record.FamilyID, time.Now().UTC())
}

func (m *Manager) revokeRefreshUser(ctx context.Context, value string) error {
	record, err := m.refreshRepository.FindByHash(ctx, jwt.HashOpaqueToken(value))
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	return m.refreshRepository.RevokeAll(ctx, record.UserEmail, time.Now().UTC())
}

func (m *Manager) clearRefreshCookie(
	c *gin.Context,
) {
	m.setRefreshCookie(c, "", -1)
}

func (m *Manager) setRefreshCookie(c *gin.Context, value string, maxAge int) {
	runtime := m.runtime()
	if runtime == nil {
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		runtime.cookieName(refreshCookie),
		value,
		maxAge,
		"/api/auth",
		"",
		runtime.secureCookies(c),
		true,
	)
}

func bearerToken(c *gin.Context) string {
	value := c.GetHeader("Authorization")
	if after, ok := strings.CutPrefix(value, "Bearer "); ok {
		return strings.TrimSpace(after)
	}

	return ""
}

func (m *Manager) bearerClaims(c *gin.Context) (accessClaims, bool) {
	token := bearerToken(c)
	if token == "" {
		return accessClaims{}, false
	}

	runtime := m.runtime()
	if runtime == nil {
		return accessClaims{}, false
	}

	claims, err := validateAccessToken(
		c.Request.Context(),
		token,
		runtime.settings.SessionSecret,
		time.Now().UTC(),
	)
	if err != nil {
		return accessClaims{}, false
	}

	if runtime.settings.AuthDisabled {
		return claims, true
	}

	if _, ok := m.actorFor(c.Request.Context(), runtime, claims); !ok {
		return accessClaims{}, false
	}

	return claims, true
}

// actorFor returns the household person behind valid access claims: the
// owner, or an invited member who was not revoked since the token was issued.
func (m *Manager) actorFor(ctx context.Context, runtime *Runtime, claims accessClaims) (actor.Actor, bool) {
	owner := strings.ToLower(runtime.settings.AllowedGoogleEmail)
	email := strings.ToLower(claims.Email)

	if constantEqual(email, owner) {
		return actor.Owner(email, claims.Name, claims.Picture), true
	}

	if m.members == nil || email == "" {
		return actor.Actor{}, false
	}

	value, err := m.members.Lookup(ctx, owner, email)
	if err != nil {
		return actor.Actor{}, false
	}

	return value, true
}
