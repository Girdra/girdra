package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/notification"
	"github.com/NyeKo-ItL/jwt"
	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	passkeyChallengeTTL    = 5 * time.Minute
	passkeyChallengeCookie = "girdra_passkey_flow" //nolint:gosec // G101: a cookie name, not a secret.
	passkeyRegistration    = "registration"
	passkeyLogin           = "login"
	originDeniedMessage    = "L’origine de la requête est refusée."
)

var errPasskeyUnavailable = errors.New("passkey repository is not configured")

type passkeyRateWindow struct {
	started time.Time
	count   int
}

// PasskeyCredential contains only the public credential material needed to
// verify future assertions. The private key remains in the authenticator.
type PasskeyCredential struct {
	ID             []byte
	UserEmail      string
	UserID         []byte
	PublicKey      []byte
	Counter        uint32
	UserPresent    bool
	UserVerified   bool
	BackupEligible bool
	BackupState    bool
	Transports     []string
	DisplayName    string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

type PasskeyCeremony struct {
	ID        string
	UserEmail string
	ReturnTo  string
	Purpose   string
	Session   []byte
	ExpiresAt time.Time
}

// PasskeyRepository stores credentials and atomically consumes ceremony state.
type PasskeyRepository interface {
	ListPasskeys(context.Context, string) ([]PasskeyCredential, error)
	FindPasskey(context.Context, []byte) (PasskeyCredential, error)
	CreatePasskey(context.Context, PasskeyCredential) error
	RenamePasskey(context.Context, string, string, string) error
	DeletePasskey(context.Context, string, string) error
	DeleteMemberPasskeys(context.Context, string) (int64, error)
	StorePasskeyCeremony(context.Context, PasskeyCeremony) error
	ConsumePasskeyCeremony(context.Context, string, string, string, time.Time) (PasskeyCeremony, error)
	UpdatePasskeyCounter(context.Context, string, []byte, uint32, uint32, webauthn.CredentialFlags, time.Time) error
}

type webauthnUser struct {
	email       string
	name        string
	id          []byte
	credentials []webauthn.Credential
}

func (u webauthnUser) WebAuthnID() []byte          { return u.id }
func (u webauthnUser) WebAuthnName() string        { return u.email }
func (u webauthnUser) WebAuthnDisplayName() string { return u.name }
func (u webauthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.credentials
}

func userHandle(email string) []byte {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))

	return sum[:]
}

func toWebAuthnCredentials(credentials []PasskeyCredential) []webauthn.Credential {
	result := make([]webauthn.Credential, 0, len(credentials))
	for _, credential := range credentials {
		transports := make([]protocol.AuthenticatorTransport, 0, len(credential.Transports))
		for _, transport := range credential.Transports {
			transports = append(transports, protocol.AuthenticatorTransport(transport))
		}

		result = append(result, webauthn.Credential{
			ID:        credential.ID,
			PublicKey: credential.PublicKey,
			Transport: transports,
			Flags: webauthn.CredentialFlags{
				UserPresent: credential.UserPresent, UserVerified: credential.UserVerified,
				BackupEligible: credential.BackupEligible, BackupState: credential.BackupState,
			},
			Authenticator: webauthn.Authenticator{
				SignCount: credential.Counter,
			},
		})
	}

	return result
}

func webAuthnFor(appDomain string) (*webauthn.WebAuthn, string, string, error) {
	host := strings.TrimSpace(strings.ToLower(appDomain))

	host = strings.TrimSuffix(host, ".")
	if host == "" || strings.ContainsAny(host, "/:@?#") {
		return nil, "", "", errors.New("domaine Girdra invalide pour WebAuthn")
	}

	// Scope Girdra credentials to the configured environment host. In
	// particular, production and preproduction must not share an eTLD+1 RP ID.
	rpID := host

	origin := "https://" + host
	if host == "localhost" || strings.HasPrefix(host, "127.") {
		origin = "http://" + host
	}

	provider, err := webauthn.New(&webauthn.Config{
		RPID: rpID, RPDisplayName: "Girdra", RPOrigins: []string{origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, "", "", err
	}

	return provider, rpID, origin, nil
}

func (m *Manager) SetPasskeyRepository(repository PasskeyRepository) {
	m.passkeys = repository
}

func (m *Manager) passkeyConfig() (*webauthn.WebAuthn, string, string, error) {
	runtime := m.runtime()
	if runtime == nil {
		return nil, "", "", errors.New("auth runtime unavailable")
	}

	provider, rpID, origin, err := webAuthnFor(runtime.settings.AppDomain)
	if err != nil {
		return nil, "", "", err
	}

	if runtime.production && !strings.HasPrefix(origin, "https://") {
		return nil, "", "", errors.New("WebAuthn exige une origine HTTPS en production")
	}

	return provider, rpID, origin, nil
}

func (m *Manager) beginPasskeyRegistration(c *gin.Context) {
	claims, ok := m.bearerClaims(c)
	if !ok {
		unauthorized(c)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	if m.passkeys == nil {
		serverError(c, errPasskeyUnavailable)

		return
	}

	provider, rpID, origin, err := m.passkeyConfig()
	if err != nil {
		serverError(c, err)

		return
	}

	email := strings.ToLower(claims.Email)

	credentials, err := m.passkeys.ListPasskeys(c.Request.Context(), email)
	if err != nil {
		serverError(c, err)

		return
	}

	user := webauthnUser{
		email: email, name: claims.Name, id: userHandle(email),
		credentials: toWebAuthnCredentials(credentials),
	}

	options, session, err := provider.BeginRegistration(
		user,
		webauthn.WithRegistrationOrigin(origin),
		webauthn.WithRegistrationRelyingPartyID(rpID),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(exclusionList(credentials)),
	)
	if err != nil {
		serverError(c, err)

		return
	}

	if err := m.recordPasskeyAudit(c, email, "account.passkey.enroll", "started"); err != nil {
		c.AbortWithStatusJSON(
			http.StatusServiceUnavailable,
			gin.H{keyDetail: "L’enregistrement est indisponible tant que le journal de sécurité ne répond pas."},
		)

		return
	}

	m.storePasskeyCeremony(c, email, "", passkeyRegistration, session, func(id string) {
		c.JSON(http.StatusOK, publicKeyOptions(options.Response, id))
	})
}

func exclusionList(credentials []PasskeyCredential) []protocol.CredentialDescriptor {
	result := make([]protocol.CredentialDescriptor, 0, len(credentials))
	for _, credential := range toWebAuthnCredentials(credentials) {
		result = append(result, credential.Descriptor())
	}

	return result
}

type passkeyRegistrationInput struct {
	ChallengeID string          `json:"challengeId"`
	Credential  json.RawMessage `json:"credential"`
	DisplayName string          `json:"displayName"`
}

func (m *Manager) finishPasskeyRegistration(c *gin.Context) {
	claims, ok := m.bearerClaims(c)
	if !ok {
		unauthorized(c)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	if m.passkeys == nil {
		serverError(c, errPasskeyUnavailable)

		return
	}

	var input passkeyRegistrationInput

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Credential) == 0 ||
		!validPasskeyName(input.DisplayName) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyDetail: "Les informations du passkey sont invalides."})

		return
	}

	session, email, _, err := m.consumePasskeyCeremony(
		c, passkeyRegistration, strings.ToLower(claims.Email), input.ChallengeID,
	)
	if err != nil {
		c.AbortWithStatusJSON(
			http.StatusUnauthorized,
			gin.H{keyDetail: "Le défi de sécurité a expiré ou a déjà été utilisé."},
		)

		return
	}

	provider, _, _, err := m.passkeyConfig()
	if err != nil {
		serverError(c, err)

		return
	}

	credentials, err := m.passkeys.ListPasskeys(c.Request.Context(), email)
	if err != nil {
		serverError(c, err)

		return
	}

	user := webauthnUser{
		email: email, name: claims.Name, id: userHandle(email),
		credentials: toWebAuthnCredentials(credentials),
	}

	parsed, err := protocol.ParseCredentialCreationResponseBytes(input.Credential)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{keyDetail: "La réponse de l’authentificateur est invalide."})

		return
	}

	credential, err := provider.CreateCredential(user, session, parsed)
	if err != nil {
		m.auditPasskey(c, email, "account.passkey.enroll", "failure")
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{keyDetail: "La vérification du passkey a échoué."})

		return
	}

	now := time.Now().UTC()

	transports := make([]string, 0, len(credential.Transport))
	for _, transport := range credential.Transport {
		transports = append(transports, string(transport))
	}

	record := PasskeyCredential{
		ID: credential.ID, UserEmail: email, UserID: userHandle(email),
		PublicKey: credential.PublicKey, Counter: credential.Authenticator.SignCount,
		UserPresent: credential.Flags.UserPresent, UserVerified: credential.Flags.UserVerified,
		BackupEligible: credential.Flags.BackupEligible, BackupState: credential.Flags.BackupState,
		Transports: transports, DisplayName: strings.TrimSpace(input.DisplayName),
		CreatedAt: now,
	}
	if err = m.passkeys.CreatePasskey(c.Request.Context(), record); err != nil {
		m.auditPasskey(c, email, "account.passkey.enroll", "failure")

		if errors.Is(err, domain.ErrConflict) {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{keyDetail: "Ce passkey est déjà associé à un compte."})

			return
		}

		serverError(c, err)

		return
	}

	m.auditPasskey(c, email, "account.passkey.enroll", "success")
	m.notifyPasskeyChange(
		c.Request.Context(),
		email,
		"Nouvelle clé d’accès ajoutée",
		"Une nouvelle clé d’accès a été enregistrée sur votre compte Girdra.",
	)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{"credential": safePasskey(record)})
}

func (m *Manager) listPasskeys(c *gin.Context) {
	claims, ok := m.bearerClaims(c)
	if !ok || m.passkeys == nil {
		unauthorized(c)

		return
	}

	credentials, err := m.passkeys.ListPasskeys(c.Request.Context(), strings.ToLower(claims.Email))
	if err != nil {
		serverError(c, err)

		return
	}

	result := make([]gin.H, 0, len(credentials))
	for _, credential := range credentials {
		result = append(result, safePasskey(credential))
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"credentials": result})
}

func (m *Manager) renamePasskey(c *gin.Context) {
	claims, ok := m.bearerClaims(c)
	if !ok {
		unauthorized(c)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	var input struct {
		DisplayName string `json:"displayName"`
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if err := c.ShouldBindJSON(&input); err != nil || !validPasskeyName(input.DisplayName) {
		c.AbortWithStatusJSON(
			http.StatusBadRequest,
			gin.H{keyDetail: "Le nom du passkey doit contenir de 1 à 80 caractères."},
		)

		return
	}

	if err := m.recordPasskeyAudit(c, claims.Email, "account.passkey.rename", "started"); err != nil {
		c.AbortWithStatusJSON(
			http.StatusServiceUnavailable,
			gin.H{keyDetail: "Le renommage est indisponible tant que le journal de sécurité ne répond pas."},
		)

		return
	}

	if err := m.passkeys.RenamePasskey(
		c.Request.Context(), strings.ToLower(claims.Email), c.Param("id"),
		strings.TrimSpace(input.DisplayName),
	); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
		} else {
			serverError(c, err)
		}

		return
	}

	m.auditPasskey(c, claims.Email, "account.passkey.rename", "success")
	m.notifyPasskeyChange(
		c.Request.Context(),
		claims.Email,
		"Clé d’accès renommée",
		"Le nom d’une clé d’accès de votre compte Girdra a été modifié.",
	)
	c.Status(http.StatusNoContent)
}

func (m *Manager) deletePasskey(c *gin.Context) {
	claims, ok := m.bearerClaims(c)
	if !ok {
		unauthorized(c)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	if !m.recentAuthentication(c, claims.Email) {
		m.auditPasskey(c, claims.Email, "account.passkey.delete", "failure")
		c.AbortWithStatusJSON(
			http.StatusForbidden,
			gin.H{keyDetail: "Reconnectez-vous avec Google ou une clé d’accès avant de supprimer ce passkey."},
		)

		return
	}

	if err := m.recordPasskeyAudit(c, claims.Email, "account.passkey.delete", "started"); err != nil {
		c.AbortWithStatusJSON(
			http.StatusServiceUnavailable,
			gin.H{keyDetail: "La suppression est indisponible tant que le journal de sécurité ne répond pas."},
		)

		return
	}

	if err := m.passkeys.DeletePasskey(
		c.Request.Context(), strings.ToLower(claims.Email), c.Param("id"),
	); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.Status(http.StatusNotFound)
		case errors.Is(err, domain.ErrConflict):
			c.AbortWithStatusJSON(
				http.StatusConflict,
				gin.H{keyDetail: "Ajoutez un autre moyen de connexion avant de supprimer ce passkey."},
			)
		default:
			serverError(c, err)
		}

		return
	}

	m.auditPasskey(c, claims.Email, "account.passkey.delete", "success")
	m.notifyPasskeyChange(
		c.Request.Context(),
		claims.Email,
		"Clé d’accès supprimée",
		"Une clé d’accès a été supprimée de votre compte Girdra.",
	)
	c.Status(http.StatusNoContent)
}

func (m *Manager) deleteMemberPasskeys(c *gin.Context) {
	claims, ok := m.bearerClaims(c)

	runtime := m.runtime()
	if !ok || runtime == nil || !constantEqual(
		strings.ToLower(claims.Email), strings.ToLower(runtime.settings.AllowedGoogleEmail),
	) {
		c.AbortWithStatus(http.StatusForbidden)

		return
	}

	memberEmail := strings.ToLower(strings.TrimSpace(c.Param("email")))
	if memberEmail == "" ||
		constantEqual(memberEmail, strings.ToLower(runtime.settings.AllowedGoogleEmail)) {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatus(http.StatusForbidden)

		return
	}

	if m.passkeys == nil {
		serverError(c, errPasskeyUnavailable)

		return
	}

	if err := m.recordPasskeyAudit(c, claims.Email, "account.passkey.member_delete", "started"); err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)

		return
	}

	count, err := m.passkeys.DeleteMemberPasskeys(c.Request.Context(), memberEmail)
	if err != nil {
		serverError(c, err)

		return
	}

	m.auditPasskey(c, claims.Email, "account.passkey.member_delete", "success")

	if count > 0 {
		m.notifyPasskeyChange(c.Request.Context(), memberEmail,
			"Clés d’accès révoquées", "Le propriétaire du foyer a révoqué les clés d’accès de votre compte Girdra.")
	}

	c.JSON(http.StatusOK, gin.H{"removed": count})
}

type passkeyLoginOptionsInput struct {
	ReturnTo string `json:"returnTo"`
}

func (m *Manager) beginPasskeyLogin(c *gin.Context) {
	if m.passkeys == nil {
		serverError(c, errPasskeyUnavailable)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	if !m.allowPasskeyLogin(c) {
		m.auditPasskey(c, "", "account.passkey.login", "failure")
		c.Header("Retry-After", "60")
		c.AbortWithStatus(http.StatusTooManyRequests)

		return
	}

	var input passkeyLoginOptionsInput
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&input); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)

			return
		}
	}

	if input.ReturnTo != "" && !validOIDCReturn(input.ReturnTo) {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	provider, _, _, err := m.passkeyConfig()
	if err != nil {
		serverError(c, err)

		return
	}

	options, session, err := provider.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		serverError(c, err)

		return
	}

	m.storePasskeyCeremony(c, "", input.ReturnTo, passkeyLogin, session, func(id string) {
		c.JSON(http.StatusOK, publicKeyOptions(options.Response, id))
	})
}

func (m *Manager) finishPasskeyLogin(c *gin.Context) {
	if m.passkeys == nil {
		serverError(c, errPasskeyUnavailable)

		return
	}

	if !m.validPasskeyOrigin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: originDeniedMessage})

		return
	}

	if !m.allowPasskeyLogin(c) {
		m.auditPasskey(c, "", "account.passkey.login", "failure")
		c.Header("Retry-After", "60")
		c.AbortWithStatus(http.StatusTooManyRequests)

		return
	}

	var input struct {
		ChallengeID string          `json:"challengeId"`
		Credential  json.RawMessage `json:"credential"`
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Credential) == 0 {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	session, _, returnTo, err := m.consumePasskeyCeremony(
		c, passkeyLogin, "", input.ChallengeID,
	)
	if err != nil {
		m.auditPasskey(c, "", "account.passkey.login", "failure")
		c.AbortWithStatusJSON(
			http.StatusUnauthorized,
			gin.H{keyDetail: "Le défi de connexion a expiré ou a déjà été utilisé."},
		)

		return
	}

	provider, _, _, err := m.passkeyConfig()
	if err != nil {
		serverError(c, err)

		return
	}

	parsed, err := protocol.ParseCredentialRequestResponseBytes(input.Credential)
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)

		return
	}

	var matched PasskeyCredential

	user, credential, err := provider.ValidatePasskeyLogin(
		func(rawID, userID []byte) (webauthn.User, error) {
			person, record, lookupErr := m.passkeyUserForCredential(
				c.Request.Context(), rawID, userID,
			)
			matched = record

			return person, lookupErr
		},
		session, parsed,
	)
	if err != nil {
		m.auditPasskey(c, "", "account.passkey.login", "failure")
		unauthorized(c)

		return
	}

	if credential.Authenticator.CloneWarning {
		m.auditPasskey(c, user.WebAuthnName(), "account.passkey.login", "failure")
		unauthorized(c)

		return
	}

	email := strings.ToLower(user.WebAuthnName())

	now := time.Now().UTC()
	if err := m.passkeys.UpdatePasskeyCounter(
		c.Request.Context(), email, credential.ID, matched.Counter,
		credential.Authenticator.SignCount, credential.Flags, now,
	); err != nil {
		m.auditPasskey(c, email, "account.passkey.login", "failure")
		unauthorized(c)

		return
	}

	person, admitted := m.actorFor(c.Request.Context(), m.runtime(), accessClaims{Email: email})
	if !admitted {
		m.auditPasskey(c, email, "account.passkey.login", "failure")
		unauthorized(c)

		return
	}

	if m.refreshRepository == nil {
		serverError(c, errors.New("refresh token repository is not configured"))

		return
	}

	deviceID, cookieErr := c.Cookie(m.runtime().cookieName(deviceCookie))
	if cookieErr != nil || !validDeviceID(deviceID) {
		deviceID, err = randomToken()
		if err != nil {
			serverError(c, err)

			return
		}

		m.setDeviceCookie(c, deviceID, int(deviceCookieTTL.Seconds()))
	}

	metadata := sessionMetadata(c, m.runtime().settings.SessionSecret, deviceID, m.runtime().production)
	metadata.AuthenticatedAt = now

	sessionRepository, supportsSessions := m.refreshRepository.(SessionRepository)
	if !supportsSessions {
		serverError(c, errors.New("session management repository is not configured"))

		return
	}

	knownDevice, err := sessionRepository.KnownDevice(c.Request.Context(), email, metadata.DeviceKey)
	if err != nil {
		serverError(c, err)

		return
	}

	var refresh string
	if knownDevice {
		refresh, err = m.issueRefreshTokenWithMetadata(
			c.Request.Context(), email, person.Name, person.Picture, "",
			now, now.Add(refreshTokenTTL), nil, metadata,
		)
	} else {
		refresh, err = m.issueNewDeviceRefresh(
			c.Request.Context(), email, person.Name, person.Picture, metadata, now,
		)
	}

	if err != nil {
		serverError(c, err)

		return
	}

	m.setRefreshCookie(c, refresh, int(refreshTokenTTL.Seconds()))

	if returnTo != "" {
		m.setOIDCSessionCookie(c, email, now.Add(flowTTL))
		c.JSON(http.StatusOK, gin.H{"redirectTo": returnTo})
	} else {
		c.JSON(http.StatusOK, gin.H{"authenticated": true})
	}

	m.auditPasskey(c, email, "account.passkey.login", "success")
}

func (m *Manager) passkeyUserForCredential(
	ctx context.Context,
	rawID, userID []byte,
) (webauthn.User, PasskeyCredential, error) {
	record, err := m.passkeys.FindPasskey(ctx, rawID)
	if err != nil || !bytes.Equal(record.UserID, userID) {
		return nil, PasskeyCredential{}, domain.ErrNotFound
	}

	credentials, err := m.passkeys.ListPasskeys(ctx, record.UserEmail)
	if err != nil {
		return nil, PasskeyCredential{}, err
	}

	person, admitted := m.actorFor(ctx, m.runtime(), accessClaims{Email: record.UserEmail})
	if !admitted || person.Email == "" || (person.Role != actor.RoleOwner && len(person.Apps) == 0) {
		return nil, PasskeyCredential{}, domain.ErrNotFound
	}

	return webauthnUser{
		email: record.UserEmail, name: person.Name, id: record.UserID,
		credentials: toWebAuthnCredentials(credentials),
	}, record, nil
}

func (m *Manager) storePasskeyCeremony(
	c *gin.Context, userEmail, returnTo, purpose string, session *webauthn.SessionData,
	done func(string),
) {
	encoded, err := json.Marshal(session)
	if err != nil {
		serverError(c, err)

		return
	}

	id, err := randomToken()
	if err != nil {
		serverError(c, err)

		return
	}

	now := time.Now().UTC()
	if err := m.passkeys.StorePasskeyCeremony(c.Request.Context(), PasskeyCeremony{
		ID: id, UserEmail: userEmail, ReturnTo: returnTo, Purpose: purpose, Session: encoded,
		ExpiresAt: now.Add(passkeyChallengeTTL),
	}); err != nil {
		serverError(c, err)

		return
	}

	runtime := m.runtime()

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(runtime.cookieName(passkeyChallengeCookie), id,
		int(passkeyChallengeTTL.Seconds()), "/api/auth/passkeys", "", runtime.production, true)
	c.Header("Cache-Control", "no-store")
	done(id)
}

func (m *Manager) consumePasskeyCeremony(
	c *gin.Context, purpose, userEmail, challengeID string,
) (webauthn.SessionData, string, string, error) {
	runtime := m.runtime()

	id, err := c.Cookie(runtime.cookieName(passkeyChallengeCookie))
	if err != nil || id == "" {
		return webauthn.SessionData{}, "", "", domain.ErrNotFound
	}

	if challengeID == "" || !constantEqual(id, challengeID) {
		return webauthn.SessionData{}, "", "", domain.ErrNotFound
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(runtime.cookieName(passkeyChallengeCookie), "", -1, "/api/auth/passkeys", "", runtime.production, true)

	ceremony, err := m.passkeys.ConsumePasskeyCeremony(
		c.Request.Context(), id, userEmail, purpose, time.Now().UTC(),
	)
	if err != nil {
		return webauthn.SessionData{}, "", "", err
	}

	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony.Session, &session); err != nil {
		return webauthn.SessionData{}, "", "", err
	}

	return session, ceremony.UserEmail, ceremony.ReturnTo, nil
}

func (m *Manager) validPasskeyOrigin(c *gin.Context) bool {
	if c.GetHeader("Origin") == "" {
		return false
	}

	_, _, origin, err := m.passkeyConfig()
	if err != nil {
		return false
	}

	parsed, err := url.Parse(c.GetHeader("Origin"))

	return err == nil && parsed.Path == "" && parsed.RawQuery == "" &&
		parsed.Fragment == "" && strings.EqualFold(parsed.String(), origin)
}

func (m *Manager) recentAuthentication(c *gin.Context, expectedEmail string) bool {
	runtime := m.runtime()
	if runtime == nil || m.refreshRepository == nil {
		return false
	}

	refresh, err := c.Cookie(runtime.cookieName(refreshCookie))
	if err != nil || refresh == "" {
		return false
	}

	record, err := m.refreshRepository.FindByHash(c.Request.Context(), jwt.HashOpaqueToken(refresh))
	if err != nil || record.RevokedAt != nil ||
		!constantEqual(strings.ToLower(record.UserEmail), strings.ToLower(expectedEmail)) ||
		!time.Now().UTC().Before(record.ExpiresAt) {
		return false
	}

	now := time.Now().UTC()

	return !record.AuthenticatedAt.IsZero() &&
		!record.AuthenticatedAt.After(now) &&
		now.Sub(record.AuthenticatedAt) <= 5*time.Minute
}

func (m *Manager) auditPasskey(c *gin.Context, email, action, outcome string) {
	_ = m.recordPasskeyAudit(c, email, action, outcome)
}

func (m *Manager) recordPasskeyAudit(c *gin.Context, email, action, outcome string) error {
	runtime := m.runtime()
	if m.securityAudit == nil || runtime == nil {
		return errors.New("passkey audit service is not configured")
	}

	owner := strings.ToLower(runtime.settings.AllowedGoogleEmail)

	actorEmail := strings.ToLower(email)
	if actorEmail == "" {
		actorEmail = "anonymous"
	}

	return m.securityAudit.Record(c.Request.Context(), owner, actorEmail, action, "passkey", outcome)
}

func (m *Manager) allowPasskeyLogin(c *gin.Context) bool {
	now := time.Now().UTC()
	runtime := m.runtime()
	trustedProxy := runtime != nil && runtime.production
	key := passkeyClientIP(c, trustedProxy)

	m.passkeyRateMu.Lock()
	defer m.passkeyRateMu.Unlock()

	if m.passkeyRate == nil {
		m.passkeyRate = make(map[string]passkeyRateWindow)
	}

	if _, exists := m.passkeyRate[key]; !exists && len(m.passkeyRate) >= 2048 {
		for candidate, entry := range m.passkeyRate {
			if now.Sub(entry.started) >= time.Minute {
				delete(m.passkeyRate, candidate)
			}
		}

		if len(m.passkeyRate) >= 2048 {
			return false
		}
	}

	window := m.passkeyRate[key]
	if window.started.IsZero() || now.Sub(window.started) >= time.Minute {
		window = passkeyRateWindow{started: now}
	}

	window.count++
	m.passkeyRate[key] = window

	return window.count <= 20
}

func passkeyClientIP(c *gin.Context, trustedProxy bool) string {
	if trustedProxy {
		if value := strings.TrimSpace(c.GetHeader("X-Real-IP")); value != "" {
			return value
		}
	}

	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err == nil && host != "" {
		return host
	}

	return "unknown"
}

func validPasskeyName(value string) bool {
	name := strings.TrimSpace(value)

	return name != "" && len([]rune(name)) <= 80
}

func safePasskey(credential PasskeyCredential) gin.H {
	return gin.H{
		"id":          base64.RawURLEncoding.EncodeToString(credential.ID),
		"displayName": credential.DisplayName,
		"createdAt":   credential.CreatedAt.UTC(),
		"lastUsedAt":  credential.LastUsedAt,
	}
}

func publicKeyOptions(options any, challengeID string) gin.H {
	encoded, err := json.Marshal(options)
	if err != nil {
		return gin.H{"challengeId": challengeID}
	}

	var result gin.H
	if err := json.Unmarshal(encoded, &result); err != nil {
		return gin.H{"challengeId": challengeID}
	}

	result["challengeId"] = challengeID

	return result
}

func (m *Manager) notifyPasskeyChange(ctx context.Context, email, title, body string) {
	if m.notifications == nil {
		return
	}

	notifyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	_, _ = m.notifications.Notify(notifyCtx, notification.Notification{
		UserID: email, Type: "security.passkey", Severity: notification.SeverityWarning,
		Title: title, Body: body, Route: "/parametres",
	}, true)
}
