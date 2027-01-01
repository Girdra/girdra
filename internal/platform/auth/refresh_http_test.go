package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/platform/webproxy"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

type loginNotificationCapture struct {
	values []notification.Notification
	err    error
}

func (n *loginNotificationCapture) Notify(
	_ context.Context,
	value notification.Notification,
	sendPush bool,
) (notification.Notification, error) {
	if n.err != nil {
		return notification.Notification{}, n.err
	}

	if !sendPush {
		return notification.Notification{}, errors.New("expected push notification")
	}

	n.values = append(n.values, value)

	return value, nil
}

type auditCapture struct{ events []securityaudit.Event }

func (r *auditCapture) Create(_ context.Context, event securityaudit.Event) error {
	r.events = append(r.events, event)

	return nil
}

func (r *auditCapture) List(
	_ context.Context,
	_ string,
	_ securityaudit.Filter,
) ([]securityaudit.Event, error) {
	return r.events, nil
}

type oidcSessionDirectoryFixture struct {
	sessions []ActiveSession
	revoked  []string
}

func (d *oidcSessionDirectoryFixture) ListAccountSessions(
	context.Context,
	string,
	time.Time,
) ([]ActiveSession, error) {
	return d.sessions, nil
}

func (d *oidcSessionDirectoryFixture) RevokeAccountSession(
	_ context.Context,
	email, id string,
	_ time.Time,
) error {
	d.revoked = append(d.revoked, email+":"+id)

	return nil
}

type httpRefreshRepository struct {
	mu                 sync.Mutex
	values             map[string]RefreshTokenRecord
	revokedFamilies    int
	revokedUsers       int
	consumeConflict    bool
	consumeHook        func()
	afterConsumeHook   func()
	initialRefreshHash string
	initialReads       int
	initialReadsReady  chan struct{}
	findError          error
	revokeError        error
	createError        error
}

func (r *httpRefreshRepository) Create(
	_ context.Context,
	value RefreshTokenRecord,
) error {
	if r.createError != nil {
		return r.createError
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.values == nil {
		r.values = map[string]RefreshTokenRecord{}
	}

	r.values[value.TokenHash] = value

	return nil
}

func (r *httpRefreshRepository) FindByHash(
	_ context.Context,
	hash string,
) (RefreshTokenRecord, error) {
	r.mu.Lock()
	if r.findError != nil {
		err := r.findError
		r.mu.Unlock()

		return RefreshTokenRecord{}, err
	}

	value, ok := r.values[hash]

	var readsReady chan struct{}

	if ok && hash == r.initialRefreshHash && r.initialReadsReady != nil {
		r.initialReads++
		if r.initialReads == 2 {
			close(r.initialReadsReady)
		}

		readsReady = r.initialReadsReady
	}
	r.mu.Unlock()

	if readsReady != nil {
		<-readsReady
	}

	if !ok {
		return RefreshTokenRecord{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *httpRefreshRepository) Consume(
	_ context.Context,
	previous RefreshTokenRecord,
	now time.Time,
) error {
	if r.consumeHook != nil {
		r.consumeHook()
	}

	r.mu.Lock()

	value, ok := r.values[previous.TokenHash]
	if !ok || value.RevokedAt != nil {
		r.mu.Unlock()

		return domain.ErrConflict
	}

	value.RevokedAt = &now
	value.LastUsedAt = now

	r.values[previous.TokenHash] = value
	if r.consumeConflict {
		r.values["winning-refresh-hash"] = RefreshTokenRecord{
			ID:        "winning-refresh-id",
			FamilyID:  value.FamilyID,
			UserEmail: value.UserEmail,
			TokenHash: "winning-refresh-hash",
			ExpiresAt: value.ExpiresAt,
		}
		r.mu.Unlock()

		if r.afterConsumeHook != nil {
			r.afterConsumeHook()
		}

		return domain.ErrConflict
	}
	r.mu.Unlock()

	if r.afterConsumeHook != nil {
		r.afterConsumeHook()
	}

	return nil
}

func (r *httpRefreshRepository) RevokeFamily(
	_ context.Context,
	familyID string,
	now time.Time,
) error {
	if r.revokeError != nil {
		return r.revokeError
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.revokedFamilies++

	for hash, value := range r.values {
		if value.FamilyID == familyID && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.values[hash] = value
		}
	}

	return nil
}

func (r *httpRefreshRepository) RevokeToken(
	_ context.Context,
	hash string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[hash]
	if ok && value.RevokedAt == nil {
		value.RevokedAt = &now
		r.values[hash] = value
	}

	return nil
}

func (r *httpRefreshRepository) RevokeAll(
	_ context.Context,
	email string,
	now time.Time,
) error {
	if r.revokeError != nil {
		return r.revokeError
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.revokedUsers++

	for hash, value := range r.values {
		if value.UserEmail == email && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.values[hash] = value
		}
	}

	return nil
}

func (r *httpRefreshRepository) ListActiveSessions(
	_ context.Context,
	email string,
	now time.Time,
) ([]ActiveSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]ActiveSession, 0)

	seen := map[string]bool{}
	for _, value := range r.values {
		if value.UserEmail != email || value.RevokedAt != nil || !now.Before(value.ExpiresAt) || seen[value.FamilyID] {
			continue
		}

		seen[value.FamilyID] = true
		result = append(result, ActiveSession{
			FamilyID: value.FamilyID, Device: value.Device, ApproxIP: value.ApproxIP,
			IssuedAt: value.IssuedAt, LastUsedAt: value.LastUsedAt,
		})
	}

	return result, nil
}

func (r *httpRefreshRepository) RevokeSession(
	_ context.Context,
	email, familyID string,
	now time.Time,
) error {
	if r.revokeError != nil {
		return r.revokeError
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	matched := false

	for hash, value := range r.values {
		if value.UserEmail == email && value.FamilyID == familyID && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.values[hash] = value
			matched = true
		}
	}

	if !matched {
		return domain.ErrNotFound
	}

	return nil
}

func (r *httpRefreshRepository) KnownDevice(
	_ context.Context,
	email, deviceKey string,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if value.UserEmail == email && value.DeviceKey == deviceKey {
			return true, nil
		}
	}

	return false, nil
}

func newHTTPRefreshTestManager(
	t *testing.T,
	repository *httpRefreshRepository,
) *Manager {
	t.Helper()

	value := settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
		Version:            1,
	}
	manager := testManager(t, value)

	return NewManagerWithRefresh(manager.controller, repository)
}

func TestActiveSessionEndpointsRequireOwnerAndRevokeSessionFamily(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repository := &httpRefreshRepository{values: map[string]RefreshTokenRecord{
		"private-hash": {
			ID: "record", FamilyID: "session-family", UserEmail: "owner@example.com",
			TokenHash: "private-hash", Device: "macOS", ApproxIP: "192.0.2.0/24",
			IssuedAt: time.Now().UTC(), LastUsedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour),
		},
	}}
	manager := newHTTPRefreshTestManager(t, repository)
	auditRepository := &auditCapture{}
	manager.securityAudit = securityaudit.NewService(auditRepository)

	access, _, err := manager.accessToken("owner@example.com", "Owner", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	request.Header.Set("Authorization", "Bearer "+access)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("list sessions status = %d, want 200: %s", response.Code, response.Body.String())
	}

	body := response.Body.String()
	for _, safeValue := range []string{"macOS", "192.0.2.0/24", "session-family"} {
		if !strings.Contains(body, safeValue) {
			t.Errorf("session response missing %q: %s", safeValue, body)
		}
	}

	for _, forbidden := range []string{"private-hash", "tokenHash", "refreshToken"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("session response exposed forbidden token material %q: %s", forbidden, body)
		}
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/auth/sessions/session-family", nil)
	request.Header.Set("Authorization", "Bearer "+access)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("revoke session status = %d, want 204: %s", response.Code, response.Body.String())
	}

	if repository.values["private-hash"].RevokedAt == nil {
		t.Fatal("session family was not revoked")
	}

	if len(auditRepository.events) != 2 ||
		auditRepository.events[0].Action != "session.revoke" ||
		auditRepository.events[0].Outcome != "started" ||
		auditRepository.events[1].Outcome != "success" {
		t.Fatalf("session revocation was not audited: %+v", auditRepository.events)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list status = %d, want 401", response.Code)
	}

	intruder, _, err := manager.accessToken("other@example.com", "Other", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/auth/sessions/session-family", nil)
	request.Header.Set("Authorization", "Bearer "+intruder)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("foreign-owner revoke status = %d, want 401", response.Code)
	}
}

func TestActiveSessionsIncludeAndRevokeOIDCApplicationSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	directory := &oidcSessionDirectoryFixture{
		sessions: []ActiveSession{{
			FamilyID: "oidc:family-1", Device: "mobile", Application: "Chores",
			IssuedAt: time.Now().UTC(), LastUsedAt: time.Now().UTC(),
		}},
	}
	manager := newHTTPRefreshTestManager(t, &httpRefreshRepository{values: map[string]RefreshTokenRecord{}})
	manager.oidcSessions = directory
	auditRepository := &auditCapture{}
	manager.securityAudit = securityaudit.NewService(auditRepository)

	access, _, err := manager.accessToken("owner@example.com", "Owner", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	request.Header.Set("Authorization", "Bearer "+access)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), `"application":"Chores"`) ||
		!strings.Contains(response.Body.String(), `"device":"mobile"`) {
		t.Fatalf("OIDC sessions missing from account list: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/auth/sessions/oidc:family-1", nil)
	request.Header.Set("Authorization", "Bearer "+access)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent || len(directory.revoked) != 1 ||
		directory.revoked[0] != "owner@example.com:family-1" {
		t.Fatalf("OIDC session revoke = status %d, revoked %#v", response.Code, directory.revoked)
	}
}

func TestSessionRevokeFailureIsAuditedWithoutReplacingBusinessError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repository := &httpRefreshRepository{
		revokeError: domain.ErrConflict,
		values:      map[string]RefreshTokenRecord{},
	}
	manager := newHTTPRefreshTestManager(t, repository)
	auditRepository := &auditCapture{}
	manager.securityAudit = securityaudit.NewService(auditRepository)

	access, _, err := manager.accessToken("owner@example.com", "Owner", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(http.MethodDelete, "/api/auth/sessions/family-id", nil)
	request.Header.Set("Authorization", "Bearer "+access)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("business error status = %d, want 500: %s", response.Code, response.Body.String())
	}

	if len(auditRepository.events) != 2 ||
		auditRepository.events[0].Outcome != "started" ||
		auditRepository.events[1].Outcome != "failure" {
		t.Fatalf("failed revocation audit events = %+v", auditRepository.events)
	}
}

func TestSessionMetadataStoresOnlyMaskedPeerAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	context.Request.RemoteAddr = "203.0.113.44:4567"
	context.Request.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X)")
	context.Request.Header.Set("X-Forwarded-For", "198.51.100.23")

	value := sessionMetadata(context, "test secret", "device-one", false)
	if value.Device != "macOS" {
		t.Fatalf("device = %q, want macOS", value.Device)
	}

	if value.ApproxIP != "203.0.113.0/24" {
		t.Fatalf("approximate peer IP = %q, want 203.0.113.0/24", value.ApproxIP)
	}

	if strings.Contains(value.ApproxIP, "198.51.100.23") || strings.Contains(value.ApproxIP, "203.0.113.44") {
		t.Fatalf("metadata retained a full or forwarded IP address: %+v", value)
	}

	if value.DeviceKey == "" || strings.Contains(value.DeviceKey, "Macintosh") {
		t.Fatalf("device identifier was not stored as a digest: %+v", value)
	}

	otherDevice := sessionMetadata(context, "test secret", "device-two", false)
	if otherDevice.DeviceKey == value.DeviceKey {
		t.Fatal("different browser identifiers produced the same device key")
	}

	context.Request.Header.Set("User-Agent", "Another browser on the same physical device")

	sameDevice := sessionMetadata(context, "test secret", "device-one", false)
	if sameDevice.DeviceKey != value.DeviceKey {
		t.Fatal("browser device identity changed with the User-Agent")
	}
}

func TestSessionMetadataTrustsOnlyConfiguredProxyAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)

	context, engine := gin.CreateTestContext(httptest.NewRecorder())
	webproxy.Trust(engine)

	context.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	context.Request.RemoteAddr = "172.20.0.2:8080"
	context.Request.Header.Set("X-Real-IP", "203.0.113.44")
	context.Request.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.55")

	trusted := sessionMetadata(context, "test secret", "device-one", true)
	if trusted.ApproxIP != "203.0.113.0/24" {
		t.Fatalf("trusted proxy IP = %q, want 203.0.113.0/24", trusted.ApproxIP)
	}

	untrusted := sessionMetadata(context, "test secret", "device-one", false)
	if untrusted.ApproxIP != "172.20.0.0/24" {
		t.Fatalf("untrusted proxy IP = %q, want peer 172.20.0.0/24", untrusted.ApproxIP)
	}
}

func TestNewDeviceLoginNotifiesAndAuditsWithoutRawAddress(t *testing.T) {
	notifier := &loginNotificationCapture{}
	auditRepository := &auditCapture{}

	manager := &Manager{
		notifications: notifier,
		securityAudit: securityaudit.NewService(auditRepository),
	}
	if err := manager.notifyNewDevice(context.Background(), "owner@example.com", SessionMetadata{
		Device: "macOS", ApproxIP: "203.0.113.0/24",
	}); err != nil {
		t.Fatal(err)
	}

	manager.auditNewDeviceLogin(context.Background(), "owner@example.com", "success")

	if len(notifier.values) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifier.values))
	}

	value := notifier.values[0]
	if value.Type != "security.new_device" || value.UserID != "owner@example.com" ||
		value.Code != "new_device_address" || value.Params["device"] != "macOS" ||
		value.Params["address"] != "203.0.113.0/24" {
		t.Fatalf("unexpected new-device notification: %+v", value)
	}

	if len(auditRepository.events) != 1 ||
		auditRepository.events[0].Action != "account.login.new_device" {
		t.Fatalf("unexpected login audit records: %+v", auditRepository.events)
	}
}

func newDeviceFailureManager(
	repository *httpRefreshRepository,
	notificationError error,
) (*Manager, *auditCapture) {
	auditRepository := &auditCapture{}
	manager := &Manager{
		refreshRepository: repository,
		notifications:     &loginNotificationCapture{err: notificationError},
		securityAudit:     securityaudit.NewService(auditRepository),
	}

	return manager, auditRepository
}

func assertNewDeviceFailureAudit(t *testing.T, repository *auditCapture) {
	t.Helper()

	if len(repository.events) != 2 ||
		repository.events[0].Outcome != "started" ||
		repository.events[1].Outcome != "failure" {
		t.Fatalf("new-device failure audit events = %+v", repository.events)
	}
}

func issueNewDeviceForTest(t *testing.T, manager *Manager) (string, error) {
	t.Helper()

	return manager.issueNewDeviceRefresh(
		context.Background(), "owner@example.com", "Owner", "",
		SessionMetadata{Device: "macOS", ApproxIP: "203.0.113.0/24"},
		time.Now().UTC(),
	)
}

func TestNewDeviceRefreshCreationFailureAuditsFailure(t *testing.T) {
	createError := errors.New("refresh creation failed")
	repository := &httpRefreshRepository{createError: createError, values: map[string]RefreshTokenRecord{}}
	manager, auditRepository := newDeviceFailureManager(repository, nil)

	refresh, err := issueNewDeviceForTest(t, manager)
	if !errors.Is(err, createError) || refresh != "" {
		t.Fatalf("refresh=%q err=%v, want no token and original creation error", refresh, err)
	}

	assertNewDeviceFailureAudit(t, auditRepository)

	if len(repository.values) != 0 {
		t.Fatalf("failed refresh issuance stored rows: %+v", repository.values)
	}
}

func TestNewDeviceNotificationFailureRevokesRefreshAndAuditsFailure(t *testing.T) {
	notifyError := errors.New("notification persistence failed")
	repository := &httpRefreshRepository{values: map[string]RefreshTokenRecord{}}
	manager, auditRepository := newDeviceFailureManager(repository, notifyError)

	refresh, err := issueNewDeviceForTest(t, manager)
	if !errors.Is(err, notifyError) || refresh != "" {
		t.Fatalf("refresh=%q err=%v, want no token and notification error", refresh, err)
	}

	assertNewDeviceFailureAudit(t, auditRepository)

	if len(repository.values) != 1 {
		t.Fatalf("refresh rows = %d, want one revoked row", len(repository.values))
	}

	for _, row := range repository.values {
		if row.RevokedAt == nil {
			t.Fatalf("new-device refresh token was not revoked: %+v", row)
		}
	}
}

func TestNewDeviceNotificationAndRevocationDoubleFailureIsSurfaced(t *testing.T) {
	notifyError := errors.New("notification persistence failed")
	revokeError := errors.New("refresh-family revocation failed")
	repository := &httpRefreshRepository{
		revokeError: revokeError,
		values:      map[string]RefreshTokenRecord{},
	}
	manager, auditRepository := newDeviceFailureManager(repository, notifyError)

	refresh, err := issueNewDeviceForTest(t, manager)
	if refresh != "" || !errors.Is(err, notifyError) || !errors.Is(err, revokeError) {
		t.Fatalf("refresh=%q err=%v, want no token and both errors", refresh, err)
	}

	assertNewDeviceFailureAudit(t, auditRepository)

	if len(repository.values) != 1 {
		t.Fatalf("refresh rows = %d, want the orphaned row retained for diagnosis", len(repository.values))
	}

	for _, row := range repository.values {
		if row.RevokedAt != nil {
			t.Fatalf("test revocation failure unexpectedly revoked refresh: %+v", row)
		}
	}
}

func TestRefreshFamilyRetainsHmacDeviceFingerprintForFutureLoginDetection(t *testing.T) {
	manager := newHTTPRefreshTestManager(t, &httpRefreshRepository{})

	repository, ok := manager.refreshRepository.(*httpRefreshRepository)
	if !ok {
		t.Fatal("manager does not retain the test refresh repository")
	}

	deviceKey := "hmac-device-identifier"

	now := time.Now().UTC()
	if _, err := manager.issueRefreshTokenWithMetadata(
		context.Background(), "owner@example.com", "Owner", "", "", now,
		now.Add(time.Hour), nil, SessionMetadata{Device: "macOS", DeviceKey: deviceKey},
	); err != nil {
		t.Fatal(err)
	}

	known, err := repository.KnownDevice(context.Background(), "owner@example.com", deviceKey)
	if err != nil || !known {
		t.Fatalf("device lookup = (%v, %v), want (true, nil)", known, err)
	}
}

func issueRotatedHTTPRefreshPair(
	t *testing.T,
	manager *Manager,
	repository *httpRefreshRepository,
) (string, string) {
	t.Helper()

	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	oldRecord, err := repository.FindByHash(
		context.Background(),
		jwt.HashOpaqueToken(oldValue),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := repository.Consume(context.Background(), oldRecord, now); err != nil {
		t.Fatal(err)
	}

	newValue, err := manager.issueRefreshToken(
		context.Background(),
		oldRecord.UserEmail,
		oldRecord.UserName,
		oldRecord.UserPicture,
		oldRecord.FamilyID,
		now,
		oldRecord.ExpiresAt,
	)
	if err != nil {
		t.Fatal(err)
	}

	return oldValue, newValue
}

func assertConsumedTokenRejected(
	t *testing.T,
	router http.Handler,
	value, action string,
	cookieName string,
) {
	t.Helper()

	replay := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	replay.AddCookie(&http.Cookie{Name: cookieName, Value: value})

	responseRecorder := httptest.NewRecorder()
	router.ServeHTTP(responseRecorder, replay)

	if responseRecorder.Code != http.StatusUnauthorized {
		t.Fatalf(
			"replay after %s status=%d, want 401",
			action,
			responseRecorder.Code,
		)
	}

	if strings.Contains(responseRecorder.Body.String(), `"accessToken"`) {
		t.Fatalf(
			"replay after %s returned an access token: %s",
			action,
			responseRecorder.Body.String(),
		)
	}
}

func TestRefreshRouteRotatesTokenOverHTTP(t *testing.T) {
	value := settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
		Version:            1,
	}
	manager := testManager(t, value)
	repository := &httpRefreshRepository{}
	manager = NewManagerWithRefresh(manager.controller, repository)

	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshTokenWithMetadata(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"https://avatar.example/alex",
		"",
		now,
		now.Add(time.Hour),
		nil,
		SessionMetadata{
			Device: "macOS", ApproxIP: "203.0.113.0/24",
			DeviceKey: "hmac-device", SessionStartedAt: now,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusOK {
		t.Fatalf(
			"refresh status=%d body=%s",
			responseRecorder.Code,
			responseRecorder.Body.String(),
		)
	}

	var response refreshOutput
	if err := json.Unmarshal(responseRecorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.AccessToken == "" || response.ExpiresAt.IsZero() {
		t.Fatalf("incomplete refresh response: %+v", response)
	}

	if record := repository.values[jwt.HashOpaqueToken(oldValue)]; record.RevokedAt == nil {
		t.Fatal("old refresh token was not consumed")
	}

	var rotatedValue string

	for _, cookie := range responseRecorder.Result().Cookies() {
		if cookie.Name == manager.runtime().cookieName(refreshCookie) {
			rotatedValue = cookie.Value
		}
	}

	rotated, exists := repository.values[jwt.HashOpaqueToken(rotatedValue)]
	if !exists || rotatedValue == "" {
		t.Fatal("replacement refresh token was not stored")
	}

	original := repository.values[jwt.HashOpaqueToken(oldValue)]
	if !rotated.SessionStartedAt.Equal(original.SessionStartedAt) {
		t.Fatalf(
			"session start moved on rotation: initial=%s rotated=%s",
			original.SessionStartedAt,
			rotated.SessionStartedAt,
		)
	}

	if rotated.DeviceKey != original.DeviceKey || rotated.ApproxIP != original.ApproxIP ||
		rotated.Device != original.Device {
		t.Fatalf("session metadata changed on refresh: initial=%+v rotated=%+v", original, rotated)
	}
}

func TestRefreshRouteFailsClosedOnConcurrentRefreshConflict(t *testing.T) {
	value := settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
		Version:            1,
	}
	manager := testManager(t, value)
	repository := &httpRefreshRepository{consumeConflict: true}
	manager = NewManagerWithRefresh(manager.controller, repository)

	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("refresh status=%d, want 401", responseRecorder.Code)
	}

	if cookies := responseRecorder.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("concurrent loser cleared the winner's cookie: %+v", cookies)
	}

	if repository.revokedFamilies != 0 {
		t.Fatalf("concurrent conflict revoked %d families", repository.revokedFamilies)
	}

	if winner := repository.values["winning-refresh-hash"]; winner.RevokedAt != nil {
		t.Fatalf("concurrent loser revoked the winning token: %+v", winner)
	}
}

func TestRefreshRouteAllowsOnlyOneOfTwoConcurrentRotations(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	oldHash := jwt.HashOpaqueToken(oldValue)
	repository.initialRefreshHash = oldHash
	repository.initialReadsReady = make(chan struct{})

	router := gin.New()
	manager.Register(router)

	responses := []*httptest.ResponseRecorder{
		httptest.NewRecorder(),
		httptest.NewRecorder(),
	}

	var requests sync.WaitGroup
	for index := range responses {
		requests.Add(1)
		go func(index int) {
			defer requests.Done()

			request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
			//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
			request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
			router.ServeHTTP(responses[index], request)
		}(index)
	}

	requests.Wait()

	successes := 0
	rejections := 0
	cookieResponses := 0

	for _, responseRecorder := range responses {
		switch responseRecorder.Code {
		case http.StatusOK:
			successes++
		case http.StatusUnauthorized:
			rejections++
		default:
			t.Fatalf("concurrent refresh status=%d body=%s", responseRecorder.Code, responseRecorder.Body.String())
		}

		if len(responseRecorder.Result().Cookies()) > 0 {
			cookieResponses++
		}
	}

	if successes != 1 || rejections != 1 || cookieResponses != 1 {
		t.Fatalf(
			"successes=%d rejections=%d cookie responses=%d, want 1 each",
			successes,
			rejections,
			cookieResponses,
		)
	}

	if repository.revokedFamilies != 0 {
		t.Fatalf("concurrent rotation revoked %d families", repository.revokedFamilies)
	}

	activeTokens := 0

	for _, token := range repository.values {
		if token.FamilyID == repository.values[oldHash].FamilyID && token.RevokedAt == nil {
			activeTokens++
		}
	}

	if activeTokens != 1 {
		t.Fatalf("active tokens in winning family = %d, want 1", activeTokens)
	}
}

func TestRefreshRouteDoesNotReturnTokenWhenFamilyRevokedBeforeConsume(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	record, err := repository.FindByHash(context.Background(), jwt.HashOpaqueToken(oldValue))
	if err != nil {
		t.Fatal(err)
	}

	repository.consumeHook = func() {
		if err := repository.RevokeFamily(context.Background(), record.FamilyID, time.Now().UTC()); err != nil {
			t.Error(err)
		}
	}

	router := gin.New()
	manager.Register(router)

	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("refresh status=%d, want 401", responseRecorder.Code)
	}

	if len(responseRecorder.Result().Cookies()) != 0 {
		t.Fatalf("failed rotation changed cookies: %+v", responseRecorder.Result().Cookies())
	}

	if len(repository.values) != 2 {
		t.Fatalf("records after raced revocation = %d, want old and replacement", len(repository.values))
	}

	for _, token := range repository.values {
		if token.FamilyID == record.FamilyID && token.RevokedAt == nil {
			t.Fatalf("family revocation missed a refresh token: %+v", token)
		}
	}
}

func TestRefreshRouteDoesNotReturnTokenWhenRevokeAllRacesAfterConsume(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	now := time.Now().UTC()

	oldValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Alex Doe",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	repository.afterConsumeHook = func() {
		if err := repository.RevokeAll(
			context.Background(),
			"owner@example.com",
			time.Now().UTC(),
		); err != nil {
			t.Error(err)
		}
	}

	router := gin.New()
	manager.Register(router)

	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("refresh status=%d, want 401", responseRecorder.Code)
	}

	if len(responseRecorder.Result().Cookies()) != 0 {
		t.Fatalf("failed rotation changed cookies: %+v", responseRecorder.Result().Cookies())
	}

	if repository.revokedUsers != 1 {
		t.Fatalf("revoke-all operations = %d, want 1", repository.revokedUsers)
	}
}

func TestRefreshRouteRejectsReplayWithinFormerGraceWindow(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	oldValue, _ := issueRotatedHTTPRefreshPair(t, manager, repository)

	router := gin.New()
	manager.Register(router)

	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: oldValue})
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("refresh status=%d, want 401", responseRecorder.Code)
	}

	if strings.Contains(responseRecorder.Body.String(), `"accessToken"`) {
		t.Fatalf("replay returned an access token: %s", responseRecorder.Body.String())
	}

	if repository.revokedFamilies != 0 {
		t.Fatalf("replay revoked %d families", repository.revokedFamilies)
	}
}

func TestRefreshRouteRejectsConsumedTokenAfterLogout(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	oldValue, currentValue := issueRotatedHTTPRefreshPair(t, manager, repository)

	router := gin.New()
	manager.Register(router)

	logout := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	logout.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: currentValue})

	logoutRecorder := httptest.NewRecorder()
	router.ServeHTTP(logoutRecorder, logout)

	if logoutRecorder.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d, want 204", logoutRecorder.Code)
	}

	assertConsumedTokenRejected(t, router, oldValue, "logout", manager.runtime().cookieName(refreshCookie))

	if repository.revokedFamilies != 1 {
		t.Fatalf("logout revoked %d families, want 1", repository.revokedFamilies)
	}
}

func TestRefreshRouteRejectsConsumedTokenAfterRevokeAll(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	oldValue, currentValue := issueRotatedHTTPRefreshPair(t, manager, repository)

	router := gin.New()
	manager.Register(router)

	revokeAll := httptest.NewRequest(http.MethodPost, "/api/auth/revoke-all", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	revokeAll.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: currentValue})

	revokeAllRecorder := httptest.NewRecorder()
	router.ServeHTTP(revokeAllRecorder, revokeAll)

	if revokeAllRecorder.Code != http.StatusNoContent {
		t.Fatalf("revoke-all status=%d, want 204", revokeAllRecorder.Code)
	}

	assertConsumedTokenRejected(t, router, oldValue, "revoke-all", manager.runtime().cookieName(refreshCookie))

	if repository.revokedUsers != 1 {
		t.Fatalf("revoke-all operations = %d, want 1", repository.revokedUsers)
	}
}

func TestRevocationErrorsKeepRefreshCookieForRetry(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
	}{
		{name: "logout", path: "/api/auth/logout"},
		{name: "revoke-all", path: "/api/auth/revoke-all"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &httpRefreshRepository{revokeError: domain.ErrConflict}
			manager := newHTTPRefreshTestManager(t, repository)
			now := time.Now().UTC()

			value, err := manager.issueRefreshToken(
				context.Background(),
				"owner@example.com",
				"Alex Doe",
				"",
				"",
				now,
				now.Add(time.Hour),
			)
			if err != nil {
				t.Fatal(err)
			}

			router := gin.New()
			manager.Register(router)

			request := httptest.NewRequest(http.MethodPost, test.path, nil)
			//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
			request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: value})

			responseRecorder := httptest.NewRecorder()
			router.ServeHTTP(responseRecorder, request)

			if responseRecorder.Code != http.StatusInternalServerError {
				t.Fatalf("status=%d, want 500", responseRecorder.Code)
			}

			if cookies := responseRecorder.Result().Cookies(); len(cookies) != 0 {
				t.Fatalf("failed revocation cleared its retry cookie: %+v", cookies)
			}
		})
	}
}

func TestRefreshReadFailureKeepsCookieForRetry(t *testing.T) {
	repository := &httpRefreshRepository{findError: domain.ErrConflict}
	manager := newHTTPRefreshTestManager(t, repository)

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: manager.runtime().cookieName(refreshCookie), Value: "opaque-token"})

	responseRecorder := httptest.NewRecorder()
	router.ServeHTTP(responseRecorder, request)

	if responseRecorder.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d, want 500", responseRecorder.Code)
	}

	if cookies := responseRecorder.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("transient read failure cleared the cookie: %+v", cookies)
	}
}

func TestExpiredRefreshCookieIsClearedWithoutUsingForeignDomainCookie(t *testing.T) {
	repository := &httpRefreshRepository{}
	manager := newHTTPRefreshTestManager(t, repository)
	now := time.Now().UTC()

	expiredValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Owner",
		"",
		"",
		now.Add(-2*time.Hour),
		now.Add(-time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	foreignDomainValue, err := manager.issueRefreshToken(
		context.Background(),
		"owner@example.com",
		"Owner",
		"",
		"",
		now,
		now.Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{
		Name:  manager.runtime().cookieName(refreshCookie),
		Value: expiredValue,
	})
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{
		Name:  refreshCookie + "_girdra_fun",
		Value: foreignDomainValue,
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("refresh status=%d, want 401", response.Code)
	}

	var cleared bool

	for _, cookie := range response.Result().Cookies() {
		if cookie.Name != manager.runtime().cookieName(refreshCookie) {
			continue
		}

		cleared = cookie.MaxAge < 0 && cookie.Value == "" &&
			cookie.Path == "/api/auth" && cookie.Domain == ""
	}

	if !cleared {
		t.Fatalf("expired host cookie was not cleared with host-only scope: %+v", response.Result().Cookies())
	}

	foreignRecord := repository.values[jwt.HashOpaqueToken(foreignDomainValue)]
	if foreignRecord.RevokedAt != nil {
		t.Fatal("foreign-domain token was revoked")
	}
}
