package auth

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/notification"
	"girdra.dev/girdra/internal/settings"
	"github.com/gin-gonic/gin"
)

const (
	attemptWindow       = 15 * time.Minute
	attemptsPerAddress  = 30
	attemptsPerAccount  = 10
	recoveriesPerHour   = 3
	recoverySendTimeout = 30 * time.Second
	passwordBodyLimit   = 16 << 10
	maxEmailLength      = 254

	auditPasswordLogin    = "account.password.login"
	auditPasswordChange   = "account.password.change"
	auditPasswordRecovery = "account.password.recovery"
	auditPasswordLink     = "account.password.link"
	auditResourcePassword = "password"
	outcomeStarted        = "started"
	outcomeSuccess        = "success"
	outcomeFailure        = "failure"

	invalidLinkMessage   = "Ce lien n’est plus valable. Demandez-en un nouveau."
	invalidBodyMessage   = "La requête est invalide."
	auditDownMessage     = "Le mot de passe ne peut pas changer tant que le journal de sécurité ne répond pas."
	sessionsLeftMessage  = "Le mot de passe est changé, mais les autres sessions n’ont pas pu être fermées."
	invalidLoginMessage  = "Adresse e-mail ou mot de passe incorrect."
	wrongPasswordMessage = "Le mot de passe actuel est incorrect." //nolint:gosec // G101: a message, not a secret.
)

// RecoveryMailer sends the link that replaces a lost password.
type RecoveryMailer interface {
	SendRecoveryLink(ctx context.Context, email, link string, expiresAt time.Time) error
}

// passwordLimits slow down password guessing. The limit of an account only
// covers unknown devices: a device that already signed in has its own budget,
// so nobody can lock the holder of the account out by failing on purpose.
type passwordLimits struct {
	address  *account.Limiter
	account  *account.Limiter
	recovery *account.Limiter
	setup    *account.Limiter
}

func newPasswordLimits() passwordLimits {
	return passwordLimits{
		address:  account.NewLimiter(attemptsPerAddress, attemptWindow, time.Now),
		account:  account.NewLimiter(attemptsPerAccount, attemptWindow, time.Now),
		recovery: account.NewLimiter(recoveriesPerHour, time.Hour, time.Now),
		setup:    account.NewLimiter(attemptsPerAccount, attemptWindow, time.Now),
	}
}

// SetAccounts enables the local sign-in with a password.
func (m *Manager) SetAccounts(accounts *account.Service, recovery RecoveryMailer) {
	m.accounts, m.recovery = accounts, recovery
}

func (m *Manager) registerPasswords(group *gin.RouterGroup) {
	group.GET("/methods", m.signInMethods)

	password := group.Group("/password", m.requirePasswords)
	password.GET("", m.Middleware(), m.passwordStatus)
	password.POST("", m.requireOrigin, m.Middleware(), m.changePassword)
	password.POST("/login", m.requireOrigin, m.passwordLogin)
	password.POST("/forgot", m.requireOrigin, m.requestRecovery)
	password.POST("/link", m.requireOrigin, m.inspectPasswordLink)
	password.POST("/redeem", m.requireOrigin, m.redeemPasswordLink)
}

// requirePasswords refuses the password endpoints before the installation.
func (m *Manager) requirePasswords(c *gin.Context) {
	runtime := m.runtime()

	switch {
	case runtime == nil || runtime.setupRequired:
		setupRequired(c)
	case m.accounts == nil:
		serverError(c, errors.New("account service is not configured"))
	default:
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, passwordBodyLimit)
	}
}

// requireOrigin refuses requests made by another site.
func (m *Manager) requireOrigin(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || !validSignInOrigin(c.GetHeader("Origin"), runtime) {
		abortDetail(c, http.StatusForbidden, originDeniedMessage)
	}
}

func validSignInOrigin(origin string, runtime *Runtime) bool {
	if runtime.settings.AcceptsOrigin(origin) {
		return true
	}

	if runtime.production {
		return false
	}

	parsed, err := url.Parse(origin)

	return err == nil && parsed.Scheme == "http" && parsed.Scheme+"://"+parsed.Host == origin &&
		(parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "::1")
}

func (m *Manager) signInMethods(c *gin.Context) {
	runtime := m.runtime()
	if runtime == nil || runtime.setupRequired {
		setupRequired(c)

		return
	}

	provider := gin.H{"enabled": runtime.settings.OIDCEnabled()}
	if runtime.settings.OIDCEnabled() {
		provider["name"] = providerName(runtime.settings)
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"password": m.accounts != nil, "passkey": m.passkeys != nil, "oidc": provider,
		"passwordRecovery": m.canMailRecovery(runtime),
	})
}

func (m *Manager) canMailRecovery(runtime *Runtime) bool {
	return m.accounts != nil && m.recovery != nil && runtime.settings.MailEnabled()
}

func providerName(value settings.RuntimeSettings) string {
	issuer := value.EffectiveOIDCIssuer()
	if issuer == settings.GoogleIssuer {
		return "Google"
	}

	if parsed, err := url.Parse(issuer); err == nil && parsed.Host != "" {
		return parsed.Host
	}

	return issuer
}

type passwordLoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	ReturnTo string `json:"returnTo"`
}

func (m *Manager) passwordLogin(c *gin.Context) {
	runtime := m.runtime()

	if runtime.settings.AuthDisabled {
		c.JSON(http.StatusOK, gin.H{keyAuthenticated: true})

		return
	}

	var input passwordLoginInput
	if !bindJSON(c, &input) {
		return
	}

	email := account.NormalizeEmail(input.Email)
	if email == "" || len(email) > maxEmailLength || (input.ReturnTo != "" &&
		!validOIDCReturn(input.ReturnTo) && !validOAuthReturn(input.ReturnTo)) {
		abortDetail(c, http.StatusBadRequest, invalidBodyMessage)

		return
	}

	succeeded, allowed := m.takeLoginAttempt(c, runtime, email)
	if !allowed {
		return
	}

	person, err := m.authenticatePassword(c, runtime, email, input.Password)
	if errors.Is(err, account.ErrInvalidCredentials) {
		m.auditPassword(c, m.knownEmail(c.Request.Context(), runtime, email), auditPasswordLogin, outcomeFailure)
		abortDetail(c, http.StatusUnauthorized, invalidLoginMessage)

		return
	}

	if err != nil {
		serverError(c, err)

		return
	}

	succeeded()

	if !m.openSession(c, runtime, email, person.Name, person.Picture) {
		return
	}

	m.auditPassword(c, email, auditPasswordLogin, outcomeSuccess)
	m.answerLogin(c, runtime, email, input.ReturnTo)
}

// authenticatePassword checks the password, then that the address still has
// access. Both refusals look the same.
func (m *Manager) authenticatePassword(
	c *gin.Context,
	runtime *Runtime,
	email, password string,
) (actor.Actor, error) {
	ctx := c.Request.Context()
	if err := m.accounts.Authenticate(ctx, email, password); err != nil {
		return actor.Actor{}, err
	}

	owner := runtime.settings.AllowedGoogleEmail
	if constantEqual(email, owner) {
		m.recordOwner(c, runtime, "", "")

		return actor.Owner(email, "", ""), nil
	}

	if m.members == nil {
		return actor.Actor{}, account.ErrInvalidCredentials
	}

	person, err := m.members.Admit(ctx, owner, email, "", "")
	if errors.Is(err, actor.ErrNotInvited) || errors.Is(err, domain.ErrNotFound) {
		return actor.Actor{}, account.ErrInvalidCredentials
	}

	return person, err
}

// takeLoginAttempt counts an attempt and answers the request when there were
// too many. succeeded gives the budget back once the password is right.
func (m *Manager) takeLoginAttempt(
	c *gin.Context,
	runtime *Runtime,
	email string,
) (succeeded func(), allowed bool) {
	deviceKey, err := m.knownDeviceKey(c, runtime, email)
	if err != nil {
		serverError(c, err)

		return nil, false
	}

	if deviceKey != "" {
		key := "device:" + email + ":" + deviceKey

		return func() { m.limits.account.Reset(key) }, takeAttempt(c, m.limits.account, key)
	}

	address, key := clientNetwork(c, runtime.production), "account:"+email
	if !takeAttempt(c, m.limits.address, address) || !takeAttempt(c, m.limits.account, key) {
		return nil, false
	}

	return func() {
		m.limits.address.Refund(address)
		m.limits.account.Reset(key)
	}, true
}

// knownDeviceKey identifies a browser that already opened a session for this
// address, and is empty for any other.
func (m *Manager) knownDeviceKey(c *gin.Context, runtime *Runtime, email string) (string, error) {
	deviceID, err := c.Cookie(runtime.cookieName(deviceCookie))
	if err != nil || !validDeviceID(deviceID) {
		return "", nil //nolint:nilerr // A missing cookie is simply an unknown device.
	}

	sessions, ok := m.refreshRepository.(SessionRepository)
	if !ok {
		return "", nil
	}

	key := sessionMetadata(c, runtime.settings.SessionSecret, deviceID, runtime.production).DeviceKey

	known, err := sessions.KnownDevice(c.Request.Context(), email, key)
	if err != nil || !known {
		return "", err
	}

	return key, nil
}

func takeAttempt(c *gin.Context, limiter *account.Limiter, key string) bool {
	allowed, retryAfter := limiter.Take(key)
	if allowed {
		return true
	}

	seconds := int(retryAfter.Seconds()) + 1
	c.Header("Retry-After", strconv.Itoa(seconds))
	abortDetail(c, http.StatusTooManyRequests,
		"Trop de tentatives. Réessayez dans "+strconv.Itoa((seconds+59)/60)+" min.")

	return false
}

// clientNetwork is the address that attempts are counted for. One IPv6
// customer owns a whole /64.
func clientNetwork(c *gin.Context, trustedProxy bool) string {
	value := passkeyClientIP(c, trustedProxy)

	address, err := netip.ParseAddr(value)
	if err != nil {
		return value
	}

	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}

	return netip.PrefixFrom(address, 64).Masked().String()
}

func (m *Manager) passwordStatus(c *gin.Context) {
	configured, err := m.accounts.HasPassword(c.Request.Context(), c.GetString("user_email"))
	if err != nil {
		serverError(c, err)

		return
	}

	c.JSON(http.StatusOK, gin.H{"configured": configured})
}

type changePasswordInput struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func (m *Manager) changePassword(c *gin.Context) {
	runtime := m.runtime()
	if runtime.settings.AuthDisabled {
		abortDetail(c, http.StatusConflict, "La connexion est désactivée sur cette instance.")

		return
	}

	var input changePasswordInput
	if !bindJSON(c, &input) {
		return
	}

	email := account.NormalizeEmail(c.GetString("user_email"))
	if !m.confirmHolder(c, email, input.CurrentPassword) {
		return
	}

	if m.recordAccountAudit(
		c.Request.Context(), email, auditPasswordChange, auditResourcePassword, outcomeStarted,
	) != nil {
		abortDetail(c, http.StatusServiceUnavailable, auditDownMessage)

		return
	}

	if err := m.accounts.SetPassword(c.Request.Context(), email, input.NewPassword); err != nil {
		m.auditPassword(c, email, auditPasswordChange, outcomeFailure)
		refusePassword(c, err)

		return
	}

	m.notifyPasswordChange(c.Request.Context(), email)

	if err := m.revokeSessions(c.Request.Context(), email); err != nil {
		m.auditPassword(c, email, auditPasswordChange, outcomeFailure)

		_ = c.Error(err)
		abortDetail(c, http.StatusInternalServerError, sessionsLeftMessage)

		return
	}

	m.auditPassword(c, email, auditPasswordChange, outcomeSuccess)

	claims, _ := m.bearerClaims(c)
	if m.openSession(c, runtime, email, claims.Name, claims.Picture) {
		c.Status(http.StatusNoContent)
	}
}

// confirmHolder asks for the current password, or for a recent sign-in when
// there is none yet: a stolen open session must not be enough.
func (m *Manager) confirmHolder(c *gin.Context, email, current string) bool {
	configured, err := m.accounts.HasPassword(c.Request.Context(), email)
	if err != nil {
		serverError(c, err)

		return false
	}

	if !configured {
		if m.recentAuthentication(c, email) {
			return true
		}

		abortDetail(c, http.StatusForbidden, "Reconnectez-vous avant de définir un mot de passe.")

		return false
	}

	key := "change:" + email
	if !takeAttempt(c, m.limits.account, key) {
		return false
	}

	err = m.accounts.Authenticate(c.Request.Context(), email, current)
	if errors.Is(err, account.ErrInvalidCredentials) {
		m.auditPassword(c, email, auditPasswordChange, outcomeFailure)
		abortDetail(c, http.StatusUnprocessableEntity, wrongPasswordMessage)

		return false
	}

	if err != nil {
		serverError(c, err)

		return false
	}

	m.limits.account.Reset(key)

	return true
}

// revokeSessions ends every browser and application session of an address.
func (m *Manager) revokeSessions(ctx context.Context, email string) error {
	if m.refreshRepository == nil {
		return errors.New("refresh token repository is not configured")
	}

	now := time.Now().UTC()
	if err := m.refreshRepository.RevokeAll(ctx, email, now); err != nil {
		return err
	}

	if m.oidcSessions == nil {
		return nil
	}

	sessions, err := m.oidcSessions.ListAccountSessions(ctx, email, now)
	if err != nil {
		return err
	}

	for _, session := range sessions {
		id := strings.TrimPrefix(session.FamilyID, "oidc:")

		err = m.oidcSessions.RevokeAccountSession(ctx, email, id, now)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}

	return nil
}

type passwordLinkInput struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// validLink reads a link whose address still has access. Attempts are not
// limited: a token cannot be guessed, and looking one up is cheap.
func (m *Manager) validLink(c *gin.Context, token string) (account.Link, bool) {
	runtime := m.runtime()

	link, err := m.accounts.InspectLink(c.Request.Context(), token)
	if err == nil && m.knownEmail(c.Request.Context(), runtime, link.Email) == "" {
		err = account.ErrInvalidLink
	}

	if err != nil {
		refusePassword(c, err)

		return account.Link{}, false
	}

	return link, true
}

func (m *Manager) inspectPasswordLink(c *gin.Context) {
	var input passwordLinkInput
	if !bindJSON(c, &input) {
		return
	}

	if link, ok := m.validLink(c, input.Token); ok {
		c.JSON(http.StatusOK, gin.H{
			keyEmail: link.Email, "purpose": link.Purpose, "expiresAt": link.ExpiresAt.UTC(),
		})
	}
}

func (m *Manager) redeemPasswordLink(c *gin.Context) {
	var input passwordLinkInput
	if !bindJSON(c, &input) {
		return
	}

	link, ok := m.validLink(c, input.Token)
	if !ok {
		return
	}

	if m.recordAccountAudit(
		c.Request.Context(), link.Email, auditPasswordLink, auditResourcePassword, outcomeStarted,
	) != nil {
		abortDetail(c, http.StatusServiceUnavailable, auditDownMessage)

		return
	}

	if _, err := m.accounts.RedeemLink(c.Request.Context(), input.Token, input.Password); err != nil {
		m.auditPassword(c, link.Email, auditPasswordLink, outcomeFailure)
		refusePassword(c, err)

		return
	}

	m.notifyPasswordChange(c.Request.Context(), link.Email)
	// The link proves the address: attempts of strangers must not delay it.
	m.limits.account.Reset("account:" + link.Email)

	if err := m.revokeSessions(c.Request.Context(), link.Email); err != nil {
		m.auditPassword(c, link.Email, auditPasswordLink, outcomeFailure)

		_ = c.Error(err)
		abortDetail(c, http.StatusInternalServerError, sessionsLeftMessage)

		return
	}

	m.auditPassword(c, link.Email, auditPasswordLink, outcomeSuccess)
	c.Status(http.StatusNoContent)
}

// requestRecovery e-mails a link to a known address. The answer never tells
// whether the address is known, and leaves before the e-mail does.
func (m *Manager) requestRecovery(c *gin.Context) {
	runtime := m.runtime()

	var input struct {
		Email string `json:"email"`
	}
	if !bindJSON(c, &input) {
		return
	}

	if !m.canMailRecovery(runtime) {
		abortDetail(c, http.StatusConflict, "Aucun serveur d’envoi d’e-mails n’est configuré.")

		return
	}

	email := account.NormalizeEmail(input.Email)
	if email == "" || len(email) > maxEmailLength {
		abortDetail(c, http.StatusBadRequest, invalidBodyMessage)

		return
	}

	if !takeAttempt(c, m.limits.address, "recovery:"+clientNetwork(c, runtime.production)) {
		return
	}

	if allowed, _ := m.limits.recovery.Take(email); allowed {
		ctx := context.WithoutCancel(c.Request.Context())
		go m.sendRecovery(ctx, runtime, email)
	}

	c.Status(http.StatusAccepted)
}

func (m *Manager) sendRecovery(ctx context.Context, runtime *Runtime, email string) {
	ctx, cancel := context.WithTimeout(ctx, recoverySendTimeout)
	defer cancel()

	if m.knownEmail(ctx, runtime, email) == "" {
		return
	}

	outcome := outcomeSuccess

	link, err := m.accounts.IssueRequestedLink(ctx, email)
	if err == nil {
		err = m.recovery.SendRecoveryLink(
			ctx, email, link.URL(runtime.settings.PublicOrigin()), link.ExpiresAt,
		)
	}

	if err != nil {
		outcome = outcomeFailure
	}

	_ = m.recordAccountAudit(ctx, email, auditPasswordRecovery, auditResourcePassword, outcome)
}

// knownEmail returns the address when it is the owner's or a member's.
func (m *Manager) knownEmail(ctx context.Context, runtime *Runtime, email string) string {
	if _, known := m.actorFor(ctx, runtime, accessClaims{Email: email}); known {
		return email
	}

	return ""
}

// auditPassword is best effort, for what already happened.
func (m *Manager) auditPassword(c *gin.Context, email, action, outcome string) {
	_ = m.recordAccountAudit(c.Request.Context(), email, action, auditResourcePassword, outcome)
}

func (m *Manager) notifyPasswordChange(ctx context.Context, email string) {
	if m.notifications == nil {
		return
	}

	notifyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	_, _ = m.notifications.Notify(notifyCtx, notification.Notification{
		UserID: email, Type: "security.password", Severity: notification.SeverityWarning,
		Title: "Mot de passe modifié",
		Body:  "Le mot de passe de votre compte Girdra a été modifié et les autres sessions sont fermées.",
		Route: "/parametres/compte",
	}, true)
}

func refusePassword(c *gin.Context, err error) {
	switch {
	case errors.Is(err, account.ErrInvalidLink):
		abortDetail(c, http.StatusNotFound, invalidLinkMessage)
	case errors.Is(err, domain.ErrInvalid):
		abortDetail(c, http.StatusUnprocessableEntity, domain.UserMessage(err))
	default:
		serverError(c, err)
	}
}

func bindJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		abortDetail(c, http.StatusBadRequest, invalidBodyMessage)

		return false
	}

	return true
}

func abortDetail(c *gin.Context, status int, detail string) {
	c.AbortWithStatusJSON(status, gin.H{keyDetail: detail})
}
