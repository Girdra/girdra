package settings

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/domain"
)

const (
	DocumentID                = "runtime"
	TypeRuntime               = "runtime"
	TypePaymentClassification = "payment_classification"

	DefaultMCPAccessTokenTTLSeconds  = 15 * 60
	DefaultMCPCodeTTLSeconds         = 5 * 60
	DefaultMCPRefreshTokenTTLSeconds = 30 * 24 * 60 * 60
	DefaultMCPSessionTimeoutSeconds  = 30 * 60
)

// Deployment environments recognised by LoadState and the runtime validation rules.
const (
	EnvironmentDevelopment = "development"
	EnvironmentTest        = "test"
	EnvironmentProduction  = "production"
)

// URL schemes accepted for the configurable endpoints.
const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

// maxDurationSeconds is the largest seconds count time.Duration can hold.
const maxDurationSeconds = uint64(math.MaxInt64 / int64(time.Second))

// SecondsDuration converts a TTL expressed in seconds to a time.Duration. Validation
// already caps the persisted values, so the clamp only guards against a document
// written outside the service (a manual edit in Mongo, say) wrapping to a negative
// duration.
func SecondsDuration(seconds uint64) time.Duration {
	if seconds > maxDurationSeconds {
		return time.Duration(math.MaxInt64)
	}

	return time.Duration(seconds) * time.Second
}

// GoogleIssuer is the OIDC issuer of the configurations made before the issuer
// became a setting.
const GoogleIssuer = "https://accounts.google.com"

// RuntimeSettings is the stored configuration of an instance. The Google
// prefix of some fields is historical: they configure any OIDC provider, and
// AllowedGoogleEmail is the e-mail address of the owner.
type RuntimeSettings struct {
	OIDCIssuer                       string            `json:"oidcIssuer"`
	GoogleClientID                   string            `json:"googleClientId"`
	GoogleClientSecret               string            `json:"googleClientSecret"`
	GoogleRedirectURL                string            `json:"googleRedirectUrl"`
	AllowedGoogleEmail               string            `json:"allowedGoogleEmail"`
	SessionSecret                    string            `json:"sessionSecret"`
	AppDomain                        string            `json:"appDomain"`
	AuthDisabled                     bool              `json:"authDisabled"`
	MCPEnabled                       bool              `json:"mcpEnabled"`
	MCPPublicBaseURL                 string            `json:"mcpPublicBaseUrl"`
	MCPAllowedOrigins                []string          `json:"mcpAllowedOrigins"`
	MCPAccessTokenTTLSeconds         uint64            `json:"mcpAccessTokenTtlSeconds"`
	MCPCodeTTLSeconds                uint64            `json:"mcpCodeTtlSeconds"`
	MCPRefreshTokenTTLSeconds        uint64            `json:"mcpRefreshTokenTtlSeconds"`
	MCPSessionTimeoutSeconds         uint64            `json:"mcpSessionTimeoutSeconds"`
	ObjectStorageEnabled             bool              `json:"objectStorageEnabled"`
	ObjectStorageEndpoint            string            `json:"objectStorageEndpoint"`
	ObjectStorageRegion              string            `json:"objectStorageRegion"`
	ObjectStorageBucket              string            `json:"objectStorageBucket"`
	ObjectStoragePrefix              string            `json:"objectStoragePrefix"`
	ObjectStorageAccessKeyID         string            `json:"objectStorageAccessKeyId"`
	ObjectStorageSecretKey           string            `json:"objectStorageSecretKey"`
	ObjectStorageUsePathStyle        bool              `json:"objectStorageUsePathStyle"`
	ConnectorEncryptionSecret        string            `json:"connectorEncryptionSecret"`
	ConnectorEncryptionSecretVersion uint64            `json:"-"`
	ConnectorEncryptionKeys          map[string]string `json:"-"`

	WebPushEnabled           bool      `json:"webPushEnabled"`
	WebPushSubject           string    `json:"webPushSubject"`
	WebPushPublicKey         string    `json:"webPushPublicKey"`
	WebPushPrivateKey        string    `json:"webPushPrivateKey"`
	MigrationAlertsEnabled   bool      `json:"migrationAlertsEnabled"`
	SMTPHost                 string    `json:"smtpHost"`
	SMTPPort                 int       `json:"smtpPort"`
	SMTPUseTLS               bool      `json:"smtpUseTls"`
	SMTPUseStartTLS          bool      `json:"smtpUseStartTls"`
	SMTPUsername             string    `json:"smtpUsername"`
	SMTPPassword             string    `json:"smtpPassword"`
	SMTPFrom                 string    `json:"smtpFrom"`
	MigrationAlertRecipients []string  `json:"migrationAlertRecipients"`
	Version                  uint64    `json:"version"`
	UpdatedAt                time.Time `json:"updatedAt"`
}

// OIDCEnabled reports whether people can sign in with the OIDC provider.
func (v RuntimeSettings) OIDCEnabled() bool { return strings.TrimSpace(v.GoogleClientID) != "" }

// EffectiveOIDCIssuer is the configured issuer, or Google by default.
func (v RuntimeSettings) EffectiveOIDCIssuer() string {
	if v.OIDCIssuer == "" {
		return GoogleIssuer
	}

	return v.OIDCIssuer
}

// MailEnabled reports whether an SMTP server can send e-mails to people.
func (v RuntimeSettings) MailEnabled() bool {
	return strings.TrimSpace(v.SMTPHost) != "" && strings.TrimSpace(v.SMTPFrom) != ""
}

// PublicOrigin is the origin people use to open the application, or an empty
// string when no domain is configured.
func (v RuntimeSettings) PublicOrigin() string {
	host := strings.TrimSuffix(strings.TrimSpace(v.AppDomain), ".")
	if host == "" {
		return ""
	}

	// The only stored address with a scheme and a port. The installation writes it,
	// and adding an OIDC provider later must not move the sign-in address.
	if base, err := parseOrigin(v.MCPPublicBaseURL); err == nil && strings.EqualFold(base.Hostname(), host) {
		return base.String()
	}

	if redirect, err := url.Parse(v.GoogleRedirectURL); err == nil && redirect.Scheme != "" {
		return redirect.Scheme + "://" + host
	}

	return schemeHTTPS + "://" + host
}

// WithPublicAddress returns the settings for another public address. The OIDC
// redirect address follows it, because both must name the same host. An MCP
// server that has its own address keeps it.
func (v RuntimeSettings) WithPublicAddress(address *url.URL) RuntimeSettings {
	former := v.PublicOrigin()
	v = normalize(v)
	v.AppDomain = address.Hostname()

	if redirect, err := url.Parse(v.GoogleRedirectURL); err == nil && redirect.Host != "" {
		if address.Scheme == schemeHTTP && redirect.Scheme == schemeHTTPS {
			// Production refuses a redirect address over plain HTTP.
			redirect.Host = address.Hostname()
		} else {
			redirect.Scheme, redirect.Host = address.Scheme, address.Host
		}

		v.GoogleRedirectURL = redirect.String()
	}

	// Only this field stores the scheme and the port of the public address.
	if v.MCPPublicBaseURL == former || v.PublicOrigin() != address.String() {
		v.MCPPublicBaseURL = address.String()
	}

	return v
}

// AcceptsOrigin reports whether origin is the public address. An instance
// installed over plain HTTP also accepts HTTPS on the same host, so that adding
// a certificate later does not lock everyone out.
func (v RuntimeSettings) AcceptsOrigin(origin string) bool {
	expected := v.PublicOrigin()
	if expected == "" {
		return false
	}

	if strings.EqualFold(origin, expected) {
		return true
	}

	parsed, err := url.Parse(expected)

	return err == nil && parsed.Scheme == schemeHTTP &&
		strings.EqualFold(origin, schemeHTTPS+"://"+parsed.Hostname())
}

type Repository interface {
	Get(context.Context) (RuntimeSettings, error)
	Save(context.Context, RuntimeSettings) (RuntimeSettings, error)
}

type Service struct {
	repository Repository
	clock      domain.Clock
}

func NewService(repository Repository, clock domain.Clock) *Service {
	return &Service{repository: repository, clock: clock}
}

func (s *Service) LoadState(
	ctx context.Context,
	environment string,
) (State, error) {
	value, err := s.repository.Get(ctx)
	if errors.Is(err, domain.ErrNotFound) &&
		(environment == EnvironmentDevelopment || environment == EnvironmentProduction) {
		secret, secretErr := NewSecret()
		if secretErr != nil {
			return State{}, fmt.Errorf(
				"generate ephemeral session secret: %w",
				secretErr,
			)
		}

		fallback := RuntimeSettings{
			SessionSecret: secret,
			UpdatedAt:     s.clock.Now().UTC(),
		}

		state := State{Settings: fallback, Ephemeral: true}
		if environment == EnvironmentDevelopment {
			state.Settings.AuthDisabled = true
		} else {
			state.SetupRequired = true
		}

		return state, nil
	}

	if err != nil {
		return State{}, fmt.Errorf("load runtime settings: %w", err)
	}

	if err := Validate(environment, value); err != nil {
		return State{}, fmt.Errorf("invalid runtime settings: %w", err)
	}

	return State{Settings: normalize(value)}, nil
}

func (s *Service) Save(
	ctx context.Context,
	environment string,
	value RuntimeSettings,
) (RuntimeSettings, error) {
	value, err := s.Prepare(environment, value)
	if err != nil {
		return RuntimeSettings{}, err
	}

	return s.repository.Save(ctx, value)
}

// Prepare normalizes and checks settings before they are stored.
func (s *Service) Prepare(environment string, value RuntimeSettings) (RuntimeSettings, error) {
	value = normalize(value)
	if err := Validate(environment, value); err != nil {
		return RuntimeSettings{}, err
	}

	value.UpdatedAt = s.clock.Now().UTC()

	return value, nil
}

func (s *Service) Configure(
	ctx context.Context,
	environment string,
	value RuntimeSettings,
) (RuntimeSettings, error) {
	current, err := s.repository.Get(ctx)
	switch {
	case err == nil:
		value.Version = current.Version
	case errors.Is(err, domain.ErrNotFound):
		value.Version = 0
	default:
		return RuntimeSettings{}, fmt.Errorf(
			"read current runtime settings: %w",
			err,
		)
	}

	return s.Save(ctx, environment, value)
}

func Validate(environment string, value RuntimeSettings) error {
	value = normalize(value)

	if environment != EnvironmentDevelopment && environment != EnvironmentTest &&
		environment != EnvironmentProduction {
		return fmt.Errorf(
			"%w: unknown environment %q",
			domain.ErrInvalid,
			environment,
		)
	}

	if environment == EnvironmentProduction && value.AuthDisabled {
		return fmt.Errorf(
			"%w: authentication cannot be disabled in production",
			domain.ErrInvalid,
		)
	}

	if len(value.SessionSecret) < 32 {
		return fmt.Errorf(
			"%w: sessionSecret must contain at least 32 bytes",
			domain.ErrInvalid,
		)
	}

	if value.ConnectorEncryptionSecret != "" && len(value.ConnectorEncryptionSecret) < 32 {
		return fmt.Errorf(
			"%w: connectorEncryptionSecret must contain at least 32 bytes",
			domain.ErrInvalid,
		)
	}

	for version, secret := range value.ConnectorEncryptionKeys {
		if len(secret) < 32 {
			return fmt.Errorf(
				"%w: connector encryption key version %s is too short",
				domain.ErrInvalid,
				version,
			)
		}
	}

	if err := validateMCP(environment, value); err != nil {
		return err
	}

	if err := validateObjectStorage(environment, value); err != nil {
		return err
	}

	if err := validateWebPush(value); err != nil {
		return err
	}

	if err := validateMigrationAlerts(value); err != nil {
		return err
	}

	if value.AuthDisabled {
		return nil
	}

	if value.AllowedGoogleEmail == "" || value.AppDomain == "" {
		return fmt.Errorf(
			"%w: missing required values: the owner e-mail (allowedGoogleEmail) and appDomain",
			domain.ErrInvalid,
		)
	}

	if parsed, err := url.Parse(schemeHTTPS + "://" + value.AppDomain); err != nil ||
		parsed.Host != value.AppDomain || parsed.Port() != "" {
		return fmt.Errorf("%w: appDomain must be a host name", domain.ErrInvalid)
	}

	return validateOIDC(environment, value)
}

// validateOIDC accepts either no provider at all or a complete one.
func validateOIDC(environment string, value RuntimeSettings) error {
	if value.GoogleClientID == "" && value.GoogleClientSecret == "" &&
		value.GoogleRedirectURL == "" && value.OIDCIssuer == "" {
		return nil
	}

	missing := make([]string, 0, 3)

	for _, field := range []struct{ name, value string }{
		{"googleClientId", value.GoogleClientID},
		{"googleClientSecret", value.GoogleClientSecret},
		{"googleRedirectUrl", value.GoogleRedirectURL},
	} {
		if field.value == "" {
			missing = append(missing, field.name)
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf(
			"%w: missing OIDC provider values: %s",
			domain.ErrInvalid,
			strings.Join(missing, ", "),
		)
	}

	if err := validateIssuer(environment, value.EffectiveOIDCIssuer()); err != nil {
		return err
	}

	redirect, err := url.Parse(value.GoogleRedirectURL)
	if err != nil || redirect.Scheme == "" || redirect.Hostname() == "" {
		return fmt.Errorf(
			"%w: googleRedirectUrl must be an absolute URL",
			domain.ErrInvalid,
		)
	}

	if environment == EnvironmentProduction && redirect.Scheme != schemeHTTPS {
		return fmt.Errorf(
			"%w: googleRedirectUrl must use HTTPS in production",
			domain.ErrInvalid,
		)
	}

	if !strings.EqualFold(
		strings.TrimSuffix(redirect.Hostname(), "."),
		strings.TrimSuffix(value.AppDomain, "."),
	) {
		return fmt.Errorf(
			"%w: googleRedirectUrl host must match appDomain",
			domain.ErrInvalid,
		)
	}

	return nil
}

func validateIssuer(environment, issuer string) error {
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS) {
		return fmt.Errorf("%w: oidcIssuer must be an absolute HTTP(S) URL", domain.ErrInvalid)
	}

	if environment == EnvironmentProduction && parsed.Scheme != schemeHTTPS {
		return fmt.Errorf("%w: oidcIssuer must use HTTPS in production", domain.ErrInvalid)
	}

	return nil
}

func validateMigrationAlerts(value RuntimeSettings) error {
	if !value.MigrationAlertsEnabled {
		return nil
	}

	if strings.TrimSpace(value.SMTPHost) == "" ||
		strings.ContainsAny(value.SMTPHost, "\r\n") {
		return fmt.Errorf("%w: smtpHost est requis", domain.ErrInvalid)
	}

	if value.SMTPPort < 1 || value.SMTPPort > 65535 {
		return fmt.Errorf(
			"%w: smtpPort doit être compris entre 1 et 65535",
			domain.ErrInvalid,
		)
	}

	if value.SMTPUseTLS && value.SMTPUseStartTLS {
		return fmt.Errorf(
			"%w: TLS et STARTTLS ne peuvent pas être activés ensemble",
			domain.ErrInvalid,
		)
	}

	from, fromErr := mail.ParseAddress(strings.TrimSpace(value.SMTPFrom))
	if fromErr != nil || from.Address == "" ||
		strings.ContainsAny(value.SMTPFrom, "\r\n") {
		return fmt.Errorf("%w: smtpFrom est invalide", domain.ErrInvalid)
	}

	if len(value.MigrationAlertRecipients) == 0 {
		return fmt.Errorf(
			"%w: au moins un destinataire d'alerte est requis",
			domain.ErrInvalid,
		)
	}

	for _, recipient := range value.MigrationAlertRecipients {
		parsed, parseErr := mail.ParseAddress(strings.TrimSpace(recipient))
		if parseErr != nil || parsed.Address == "" ||
			strings.ContainsAny(recipient, "\r\n") {
			return fmt.Errorf(
				"%w: destinataire d'alerte invalide",
				domain.ErrInvalid,
			)
		}
	}

	if (value.SMTPUsername == "") != (value.SMTPPassword == "") {
		return fmt.Errorf(
			"%w: smtpUsername et smtpPassword doivent être fournis ensemble",
			domain.ErrInvalid,
		)
	}

	return nil
}

func validateWebPush(value RuntimeSettings) error {
	if !value.WebPushEnabled {
		return nil
	}

	if strings.TrimSpace(value.WebPushSubject) == "" ||
		strings.TrimSpace(value.WebPushPublicKey) == "" ||
		strings.TrimSpace(value.WebPushPrivateKey) == "" {
		return fmt.Errorf(
			"%w: web push requires subject and VAPID keys",
			domain.ErrInvalid,
		)
	}

	return nil
}

func validateMCP(environment string, value RuntimeSettings) error {
	if value.MCPCodeTTLSeconds < 60 || value.MCPCodeTTLSeconds > 15*60 {
		return fmt.Errorf(
			"%w: mcpCodeTtlSeconds must be between 60 and 900",
			domain.ErrInvalid,
		)
	}

	if value.MCPAccessTokenTTLSeconds < 5*60 ||
		value.MCPAccessTokenTTLSeconds > 24*60*60 {
		return fmt.Errorf(
			"%w: mcpAccessTokenTtlSeconds must be between 300 and 86400",
			domain.ErrInvalid,
		)
	}

	if value.MCPRefreshTokenTTLSeconds < 60*60 ||
		value.MCPRefreshTokenTTLSeconds > 365*24*60*60 {
		return fmt.Errorf(
			"%w: mcpRefreshTokenTtlSeconds must be between 3600 and 31536000",
			domain.ErrInvalid,
		)
	}

	if value.MCPSessionTimeoutSeconds < 60 ||
		value.MCPSessionTimeoutSeconds > 24*60*60 {
		return fmt.Errorf(
			"%w: mcpSessionTimeoutSeconds must be between 60 and 86400",
			domain.ErrInvalid,
		)
	}

	if value.MCPCodeTTLSeconds >= value.MCPAccessTokenTTLSeconds ||
		value.MCPAccessTokenTTLSeconds >= value.MCPRefreshTokenTTLSeconds {
		return fmt.Errorf(
			"%w: MCP TTLs must satisfy code < access token < refresh token",
			domain.ErrInvalid,
		)
	}

	if !value.MCPEnabled {
		return nil
	}

	base, err := parseOrigin(value.MCPPublicBaseURL)
	if err != nil {
		return fmt.Errorf(
			"%w: mcpPublicBaseUrl must be an absolute origin without path, query or fragment",
			domain.ErrInvalid,
		)
	}

	if environment == EnvironmentProduction && base.Scheme != schemeHTTPS {
		return fmt.Errorf(
			"%w: mcpPublicBaseUrl must use HTTPS in production",
			domain.ErrInvalid,
		)
	}

	if len(value.MCPAllowedOrigins) == 0 {
		return fmt.Errorf(
			"%w: mcpAllowedOrigins must contain at least one exact origin when MCP is enabled",
			domain.ErrInvalid,
		)
	}

	seen := make(map[string]struct{}, len(value.MCPAllowedOrigins))
	for _, raw := range value.MCPAllowedOrigins {
		origin, originErr := parseOrigin(raw)
		if originErr != nil || origin.String() != raw {
			return fmt.Errorf(
				"%w: each mcpAllowedOrigins value must be a normalized exact origin",
				domain.ErrInvalid,
			)
		}

		if environment == EnvironmentProduction && origin.Scheme != schemeHTTPS &&
			!isLoopbackHost(origin.Hostname()) {
			return fmt.Errorf(
				"%w: mcpAllowedOrigins must use HTTPS in production except for loopback hosts",
				domain.ErrInvalid,
			)
		}

		if _, exists := seen[raw]; exists {
			return fmt.Errorf(
				"%w: mcpAllowedOrigins must not contain duplicates",
				domain.ErrInvalid,
			)
		}

		seen[raw] = struct{}{}
	}

	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

func parseOrigin(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		parsed.User != nil ||
		parsed.Path != "" ||
		parsed.RawQuery != "" ||
		parsed.Fragment != "" {
		return nil, domain.ErrInvalid
	}

	if parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS ||
		strings.Contains(parsed.Host, "*") {
		return nil, domain.ErrInvalid
	}

	return parsed, nil
}

func validateObjectStorage(environment string, value RuntimeSettings) error {
	if !value.ObjectStorageEnabled {
		return nil
	}

	for name, current := range map[string]string{
		"objectStorageEndpoint":    value.ObjectStorageEndpoint,
		"objectStorageRegion":      value.ObjectStorageRegion,
		"objectStorageBucket":      value.ObjectStorageBucket,
		"objectStorageAccessKeyId": value.ObjectStorageAccessKeyID,
		"objectStorageSecretKey":   value.ObjectStorageSecretKey,
	} {
		if current == "" {
			return fmt.Errorf(
				"%w: %s is required when object storage is enabled",
				domain.ErrInvalid,
				name,
			)
		}
	}

	endpoint, err := url.Parse(value.ObjectStorageEndpoint)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" ||
		endpoint.User != nil ||
		endpoint.RawQuery != "" ||
		endpoint.Fragment != "" ||
		(endpoint.Scheme != schemeHTTP && endpoint.Scheme != schemeHTTPS) {
		return fmt.Errorf(
			"%w: objectStorageEndpoint must be an absolute HTTP(S) URL",
			domain.ErrInvalid,
		)
	}

	if environment == EnvironmentProduction && endpoint.Scheme != schemeHTTPS {
		return fmt.Errorf(
			"%w: objectStorageEndpoint must use HTTPS in production",
			domain.ErrInvalid,
		)
	}

	if strings.ContainsAny(value.ObjectStorageBucket, "/\\") {
		return fmt.Errorf(
			"%w: objectStorageBucket must be a bucket name, not a path",
			domain.ErrInvalid,
		)
	}

	if strings.Contains(value.ObjectStoragePrefix, "..") ||
		strings.Contains(value.ObjectStoragePrefix, "\\") {
		return fmt.Errorf(
			"%w: objectStoragePrefix must not contain path traversal",
			domain.ErrInvalid,
		)
	}

	return nil
}

func normalize(value RuntimeSettings) RuntimeSettings {
	value.OIDCIssuer = strings.TrimSpace(value.OIDCIssuer)
	value.GoogleClientID = strings.TrimSpace(value.GoogleClientID)
	value.GoogleClientSecret = strings.TrimSpace(value.GoogleClientSecret)
	value.GoogleRedirectURL = strings.TrimSpace(value.GoogleRedirectURL)
	value.AllowedGoogleEmail = strings.ToLower(
		strings.TrimSpace(value.AllowedGoogleEmail),
	)
	value.AppDomain = strings.TrimSpace(
		strings.TrimSuffix(value.AppDomain, "."),
	)
	value.MCPPublicBaseURL = strings.TrimRight(
		strings.TrimSpace(value.MCPPublicBaseURL),
		"/",
	)
	value.ObjectStorageEndpoint = strings.TrimRight(
		strings.TrimSpace(value.ObjectStorageEndpoint),
		"/",
	)
	value.ObjectStorageRegion = strings.TrimSpace(value.ObjectStorageRegion)
	value.ObjectStorageBucket = strings.TrimSpace(value.ObjectStorageBucket)
	value.ObjectStoragePrefix = strings.Trim(
		strings.TrimSpace(value.ObjectStoragePrefix),
		"/",
	)
	value.ObjectStorageAccessKeyID = strings.TrimSpace(
		value.ObjectStorageAccessKeyID,
	)

	value.ObjectStorageSecretKey = strings.TrimSpace(
		value.ObjectStorageSecretKey,
	)

	value.ConnectorEncryptionSecret = strings.TrimSpace(value.ConnectorEncryptionSecret)

	if value.ConnectorEncryptionSecret != "" && value.ConnectorEncryptionSecretVersion == 0 {
		value.ConnectorEncryptionSecretVersion = 1
	}

	value.ConnectorEncryptionKeys = normalizeConnectorEncryptionKeys(
		value.ConnectorEncryptionSecret,
		value.ConnectorEncryptionSecretVersion,
		value.ConnectorEncryptionKeys,
	)
	if value.MCPPublicBaseURL == "" && value.AppDomain != "" {
		scheme := schemeHTTPS
		if redirect, err := url.Parse(value.GoogleRedirectURL); err == nil &&
			redirect.Scheme != "" {
			scheme = redirect.Scheme
		}

		value.MCPPublicBaseURL = scheme + "://" + value.AppDomain
	}

	origins := make([]string, 0, len(value.MCPAllowedOrigins))
	for _, origin := range value.MCPAllowedOrigins {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			origins = append(origins, origin)
		}
	}

	value.MCPAllowedOrigins = origins
	if value.MCPAccessTokenTTLSeconds == 0 {
		value.MCPAccessTokenTTLSeconds = DefaultMCPAccessTokenTTLSeconds
	}

	if value.MCPCodeTTLSeconds == 0 {
		value.MCPCodeTTLSeconds = DefaultMCPCodeTTLSeconds
	}

	if value.MCPRefreshTokenTTLSeconds == 0 {
		value.MCPRefreshTokenTTLSeconds = DefaultMCPRefreshTokenTTLSeconds
	}

	if value.MCPSessionTimeoutSeconds == 0 {
		value.MCPSessionTimeoutSeconds = DefaultMCPSessionTimeoutSeconds
	}

	return value
}

func normalizeConnectorEncryptionKeys(
	current string,
	version uint64,
	keys map[string]string,
) map[string]string {
	result := make(map[string]string, len(keys)+1)
	for key, value := range keys {
		if strings.TrimSpace(key) != "" && strings.TrimSpace(value) != "" {
			result[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}

	if current == "" {
		return result
	}

	if version == 0 {
		version = 1
	}

	key := strconv.FormatUint(version, 10)
	if result[key] == "" {
		result[key] = current
	}

	return result
}

// NewSecret returns 32 random bytes in a printable form.
func NewSecret() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}
