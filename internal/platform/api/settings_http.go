package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/settings"
	"github.com/danielgtaylor/huma/v2"
)

type runtimeRefreshBody struct {
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitempty"`
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	Error         string     `json:"error,omitempty"`
}
type runtimeSettingsBody struct {
	OIDCIssuer                          string   `json:"oidcIssuer"`
	GoogleClientID                      string   `json:"googleClientId"`
	GoogleClientSecretConfigured        bool     `json:"googleClientSecretConfigured"`
	GoogleRedirectURL                   string   `json:"googleRedirectUrl"`
	AllowedGoogleEmail                  string   `json:"allowedGoogleEmail"`
	SessionSecretConfigured             bool     `json:"sessionSecretConfigured"`
	AppDomain                           string   `json:"appDomain"`
	AuthDisabled                        bool     `json:"authDisabled"`
	MCPEnabled                          bool     `json:"mcpEnabled"`
	MCPPublicBaseURL                    string   `json:"mcpPublicBaseUrl"`
	MCPAllowedOrigins                   []string `json:"mcpAllowedOrigins"`
	MCPAccessTokenTTLSeconds            uint64   `json:"mcpAccessTokenTtlSeconds"`
	MCPCodeTTLSeconds                   uint64   `json:"mcpCodeTtlSeconds"`
	MCPRefreshTokenTTLSeconds           uint64   `json:"mcpRefreshTokenTtlSeconds"`
	MCPSessionTimeoutSeconds            uint64   `json:"mcpSessionTimeoutSeconds"`
	LocalStorageWritable                bool     `json:"localStorageWritable"`
	ObjectStorageEnabled                bool     `json:"objectStorageEnabled"`
	ObjectStorageEndpoint               string   `json:"objectStorageEndpoint"`
	ObjectStorageRegion                 string   `json:"objectStorageRegion"`
	ObjectStorageBucket                 string   `json:"objectStorageBucket"`
	ObjectStoragePrefix                 string   `json:"objectStoragePrefix"`
	ObjectStorageAccessKeyID            string   `json:"objectStorageAccessKeyId"`
	ObjectStorageSecretConfigured       bool     `json:"objectStorageSecretConfigured"`
	ObjectStorageUsePathStyle           bool     `json:"objectStorageUsePathStyle"`
	ConnectorEncryptionSecretConfigured bool     `json:"connectorEncryptionSecretConfigured"`

	WebPushEnabled              bool               `json:"webPushEnabled"`
	WebPushSubject              string             `json:"webPushSubject"`
	WebPushPublicKey            string             `json:"webPushPublicKey"`
	WebPushPrivateKeyConfigured bool               `json:"webPushPrivateKeyConfigured"`
	MigrationAlertsEnabled      bool               `json:"migrationAlertsEnabled"`
	SMTPHost                    string             `json:"smtpHost"`
	SMTPPort                    int                `json:"smtpPort"`
	SMTPUseTLS                  bool               `json:"smtpUseTls"`
	SMTPUseStartTLS             bool               `json:"smtpUseStartTls"`
	SMTPUsername                string             `json:"smtpUsername"`
	SMTPPasswordConfigured      bool               `json:"smtpPasswordConfigured"`
	SMTPFrom                    string             `json:"smtpFrom"`
	MigrationAlertRecipients    []string           `json:"migrationAlertRecipients"`
	Version                     uint64             `json:"version"`
	ActiveVersion               uint64             `json:"activeVersion"`
	UpdatedAt                   time.Time          `json:"updatedAt"`
	Refresh                     runtimeRefreshBody `json:"refresh"`
}
type runtimeSettingsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         runtimeSettingsBody
}
type secretUpdate struct {
	Mode  string `json:"mode"            enum:"keep,replace"`
	Value string `json:"value,omitempty"`
}
type runtimeSettingsInput struct {
	Body struct {
		OIDCIssuer                string       `json:"oidcIssuer" required:"false"`
		GoogleClientID            string       `json:"googleClientId"`
		GoogleClientSecret        secretUpdate `json:"googleClientSecret"`
		GoogleRedirectURL         string       `json:"googleRedirectUrl"`
		AllowedGoogleEmail        string       `json:"allowedGoogleEmail"`
		SessionSecret             secretUpdate `json:"sessionSecret"`
		AppDomain                 string       `json:"appDomain"`
		AuthDisabled              bool         `json:"authDisabled"`
		MCPEnabled                bool         `json:"mcpEnabled" required:"false"`
		MCPPublicBaseURL          string       `json:"mcpPublicBaseUrl" required:"false"`
		MCPAllowedOrigins         []string     `json:"mcpAllowedOrigins" required:"false"`
		MCPAccessTokenTTLSeconds  uint64       `json:"mcpAccessTokenTtlSeconds" required:"false"`
		MCPCodeTTLSeconds         uint64       `json:"mcpCodeTtlSeconds" required:"false"`
		MCPRefreshTokenTTLSeconds uint64       `json:"mcpRefreshTokenTtlSeconds" required:"false"`
		MCPSessionTimeoutSeconds  uint64       `json:"mcpSessionTimeoutSeconds" required:"false"`
		ObjectStorageEnabled      bool         `json:"objectStorageEnabled" required:"false"`
		ObjectStorageEndpoint     string       `json:"objectStorageEndpoint" required:"false"`
		ObjectStorageRegion       string       `json:"objectStorageRegion" required:"false"`
		ObjectStorageBucket       string       `json:"objectStorageBucket" required:"false"`
		ObjectStoragePrefix       string       `json:"objectStoragePrefix" required:"false"`
		ObjectStorageAccessKeyID  string       `json:"objectStorageAccessKeyId" required:"false"`
		ObjectStorageSecretKey    secretUpdate `json:"objectStorageSecretKey" required:"false"`
		ObjectStorageUsePathStyle bool         `json:"objectStorageUsePathStyle" required:"false"`
		ConnectorEncryptionSecret secretUpdate `json:"connectorEncryptionSecret" required:"false"`

		WebPushEnabled           bool         `json:"webPushEnabled" required:"false"`
		WebPushSubject           string       `json:"webPushSubject" required:"false"`
		WebPushPublicKey         string       `json:"webPushPublicKey" required:"false"`
		WebPushPrivateKey        secretUpdate `json:"webPushPrivateKey" required:"false"`
		MigrationAlertsEnabled   bool         `json:"migrationAlertsEnabled" required:"false"`
		SMTPHost                 string       `json:"smtpHost" required:"false"`
		SMTPPort                 int          `json:"smtpPort" required:"false"`
		SMTPUseTLS               bool         `json:"smtpUseTls" required:"false"`
		SMTPUseStartTLS          bool         `json:"smtpUseStartTls" required:"false"`
		SMTPUsername             string       `json:"smtpUsername" required:"false"`
		SMTPPassword             secretUpdate `json:"smtpPassword" required:"false"`
		SMTPFrom                 string       `json:"smtpFrom" required:"false"`
		MigrationAlertRecipients []string     `json:"migrationAlertRecipients" required:"false"`
		Version                  uint64       `json:"version" minimum:"0"`
	}
}

func (h *Handler) runtimeView() runtimeSettingsBody {
	snapshot := h.settings.Current()
	value := snapshot.State.Settings

	return runtimeSettingsBody{
		OIDCIssuer:                          value.OIDCIssuer,
		GoogleClientID:                      value.GoogleClientID,
		GoogleClientSecretConfigured:        value.GoogleClientSecret != "",
		GoogleRedirectURL:                   value.GoogleRedirectURL,
		AllowedGoogleEmail:                  value.AllowedGoogleEmail,
		SessionSecretConfigured:             value.SessionSecret != "",
		AppDomain:                           value.AppDomain,
		AuthDisabled:                        value.AuthDisabled,
		MCPEnabled:                          value.MCPEnabled,
		MCPPublicBaseURL:                    value.MCPPublicBaseURL,
		MCPAllowedOrigins:                   value.MCPAllowedOrigins,
		MCPAccessTokenTTLSeconds:            value.MCPAccessTokenTTLSeconds,
		MCPCodeTTLSeconds:                   value.MCPCodeTTLSeconds,
		MCPRefreshTokenTTLSeconds:           value.MCPRefreshTokenTTLSeconds,
		MCPSessionTimeoutSeconds:            value.MCPSessionTimeoutSeconds,
		LocalStorageWritable:                h.localStorage != nil && h.localStorage.Check() == nil,
		ObjectStorageEnabled:                value.ObjectStorageEnabled,
		ObjectStorageEndpoint:               value.ObjectStorageEndpoint,
		ObjectStorageRegion:                 value.ObjectStorageRegion,
		ObjectStorageBucket:                 value.ObjectStorageBucket,
		ObjectStoragePrefix:                 value.ObjectStoragePrefix,
		ObjectStorageAccessKeyID:            value.ObjectStorageAccessKeyID,
		ObjectStorageSecretConfigured:       value.ObjectStorageSecretKey != "",
		ObjectStorageUsePathStyle:           value.ObjectStorageUsePathStyle,
		ConnectorEncryptionSecretConfigured: value.ConnectorEncryptionSecret != "",

		WebPushEnabled:              value.WebPushEnabled,
		WebPushSubject:              value.WebPushSubject,
		WebPushPublicKey:            value.WebPushPublicKey,
		WebPushPrivateKeyConfigured: value.WebPushPrivateKey != "",
		MigrationAlertsEnabled:      value.MigrationAlertsEnabled,
		SMTPHost:                    value.SMTPHost,
		SMTPPort:                    value.SMTPPort,
		SMTPUseTLS:                  value.SMTPUseTLS,
		SMTPUseStartTLS:             value.SMTPUseStartTLS,
		SMTPUsername:                value.SMTPUsername,
		SMTPPasswordConfigured:      value.SMTPPassword != "",
		SMTPFrom:                    value.SMTPFrom,
		MigrationAlertRecipients:    value.MigrationAlertRecipients,
		Version:                     snapshot.ObservedVersion,
		ActiveVersion:               value.Version,
		UpdatedAt:                   value.UpdatedAt,
		Refresh: runtimeRefreshBody{
			LastAttemptAt: snapshot.Refresh.LastAttemptAt,
			LastSuccessAt: snapshot.Refresh.LastSuccessAt,
			Error:         snapshot.Refresh.LastError,
		},
	}
}

func (h *Handler) getRuntimeSettings(
	context.Context,
	*struct{},
) (*runtimeSettingsOutput, error) {
	return &runtimeSettingsOutput{
		CacheControl: cacheControlNoStore,
		Body:         h.runtimeView(),
	}, nil
}

func (h *Handler) updateRuntimeSettings(
	ctx context.Context,
	in *runtimeSettingsInput,
) (*runtimeSettingsOutput, error) {
	current := h.settings.Current()
	if current == nil {
		return nil, huma.NewError(
			http.StatusServiceUnavailable,
			"Configuration indisponible.",
		)
	}

	if in.Body.Version != current.ObservedVersion {
		return nil, huma.NewError(
			http.StatusConflict,
			"La configuration a été modifiée ailleurs.",
		)
	}

	clientSecret, err := applySecret(
		in.Body.GoogleClientSecret,
		current.State.Settings.GoogleClientSecret,
	)
	if err != nil {
		return nil, problem(err)
	}

	sessionSecret, err := applySecret(
		in.Body.SessionSecret,
		current.State.Settings.SessionSecret,
	)
	if err != nil {
		return nil, problem(err)
	}

	objectStorageSecretUpdate := in.Body.ObjectStorageSecretKey
	if objectStorageSecretUpdate.Mode == "" {
		objectStorageSecretUpdate.Mode = secretModeKeep
	}

	objectStorageSecretKey, err := applySecret(
		objectStorageSecretUpdate,
		current.State.Settings.ObjectStorageSecretKey,
	)
	if err != nil {
		return nil, problem(err)
	}

	webPushPrivateKeyUpdate := in.Body.WebPushPrivateKey
	if webPushPrivateKeyUpdate.Mode == "" {
		webPushPrivateKeyUpdate.Mode = secretModeKeep
	}

	webPushPrivateKey, err := applySecret(
		webPushPrivateKeyUpdate,
		current.State.Settings.WebPushPrivateKey,
	)
	if err != nil {
		return nil, problem(err)
	}

	smtpPasswordUpdate := in.Body.SMTPPassword
	if smtpPasswordUpdate.Mode == "" {
		smtpPasswordUpdate.Mode = secretModeKeep
	}

	smtpPassword, err := applySecret(
		smtpPasswordUpdate,
		current.State.Settings.SMTPPassword,
	)
	if err != nil {
		return nil, problem(err)
	}

	connectorEncryptionSecretUpdate := in.Body.ConnectorEncryptionSecret
	if connectorEncryptionSecretUpdate.Mode == "" {
		connectorEncryptionSecretUpdate.Mode = secretModeKeep
	}

	connectorEncryptionSecret, err := applySecret(
		connectorEncryptionSecretUpdate,
		current.State.Settings.ConnectorEncryptionSecret,
	)
	if err != nil {
		return nil, problem(err)
	}

	connectorEncryptionVersion := current.State.Settings.ConnectorEncryptionSecretVersion
	connectorEncryptionKeys := cloneStringMap(current.State.Settings.ConnectorEncryptionKeys)

	if connectorEncryptionSecretUpdate.Mode == "replace" {
		if connectorEncryptionVersion == 0 {
			connectorEncryptionVersion = 1
		}

		connectorEncryptionVersion++

		if connectorEncryptionKeys == nil {
			connectorEncryptionKeys = map[string]string{}
		}

		connectorEncryptionKeys[strconv.FormatUint(connectorEncryptionVersion, 10)] = connectorEncryptionSecret
	}

	value := settings.RuntimeSettings{
		OIDCIssuer:                       in.Body.OIDCIssuer,
		GoogleClientID:                   in.Body.GoogleClientID,
		GoogleClientSecret:               clientSecret,
		GoogleRedirectURL:                in.Body.GoogleRedirectURL,
		AllowedGoogleEmail:               in.Body.AllowedGoogleEmail,
		SessionSecret:                    sessionSecret,
		AppDomain:                        in.Body.AppDomain,
		AuthDisabled:                     in.Body.AuthDisabled,
		MCPEnabled:                       in.Body.MCPEnabled,
		MCPPublicBaseURL:                 in.Body.MCPPublicBaseURL,
		MCPAllowedOrigins:                in.Body.MCPAllowedOrigins,
		MCPAccessTokenTTLSeconds:         in.Body.MCPAccessTokenTTLSeconds,
		MCPCodeTTLSeconds:                in.Body.MCPCodeTTLSeconds,
		MCPRefreshTokenTTLSeconds:        in.Body.MCPRefreshTokenTTLSeconds,
		MCPSessionTimeoutSeconds:         in.Body.MCPSessionTimeoutSeconds,
		ObjectStorageEnabled:             in.Body.ObjectStorageEnabled,
		ObjectStorageEndpoint:            in.Body.ObjectStorageEndpoint,
		ObjectStorageRegion:              in.Body.ObjectStorageRegion,
		ObjectStorageBucket:              in.Body.ObjectStorageBucket,
		ObjectStoragePrefix:              in.Body.ObjectStoragePrefix,
		ObjectStorageAccessKeyID:         in.Body.ObjectStorageAccessKeyID,
		ObjectStorageSecretKey:           objectStorageSecretKey,
		ObjectStorageUsePathStyle:        in.Body.ObjectStorageUsePathStyle,
		ConnectorEncryptionSecret:        connectorEncryptionSecret,
		ConnectorEncryptionSecretVersion: connectorEncryptionVersion,
		ConnectorEncryptionKeys:          connectorEncryptionKeys,

		WebPushEnabled:           in.Body.WebPushEnabled,
		WebPushSubject:           in.Body.WebPushSubject,
		WebPushPublicKey:         in.Body.WebPushPublicKey,
		WebPushPrivateKey:        webPushPrivateKey,
		MigrationAlertsEnabled:   in.Body.MigrationAlertsEnabled,
		SMTPHost:                 in.Body.SMTPHost,
		SMTPPort:                 in.Body.SMTPPort,
		SMTPUseTLS:               in.Body.SMTPUseTLS,
		SMTPUseStartTLS:          in.Body.SMTPUseStartTLS,
		SMTPUsername:             in.Body.SMTPUsername,
		SMTPPassword:             smtpPassword,
		SMTPFrom:                 in.Body.SMTPFrom,
		MigrationAlertRecipients: in.Body.MigrationAlertRecipients,
		Version:                  in.Body.Version,
	}
	if strings.TrimSpace(value.GoogleClientID+value.GoogleRedirectURL+value.OIDCIssuer) == "" {
		// Emptying the provider turns it off: its secret has no use any more.
		value.GoogleClientSecret = ""
	}

	if err = h.checkSignInSettings(ctx, current.State.Settings, value); err != nil {
		return nil, problem(err)
	}

	if _, err = h.settings.Update(ctx, value); err != nil {
		return nil, problem(err)
	}

	return &runtimeSettingsOutput{
		CacheControl: cacheControlNoStore,
		Body:         h.runtimeView(),
	}, nil
}

// checkSignInSettings refuses a change that would leave the owner without any
// way to sign in, and a new OIDC issuer that does not answer.
func (h *Handler) checkSignInSettings(ctx context.Context, current, next settings.RuntimeSettings) error {
	if next.AuthDisabled {
		return nil
	}

	owner := account.NormalizeEmail(next.AllowedGoogleEmail)

	if next.OIDCEnabled() {
		unchanged := current.OIDCEnabled() && !current.AuthDisabled &&
			strings.TrimSpace(next.OIDCIssuer) == current.OIDCIssuer
		if unchanged || h.checkIssuer == nil {
			return nil
		}

		next.OIDCIssuer = strings.TrimSpace(next.OIDCIssuer)
		if err := h.checkIssuer(ctx, next.EffectiveOIDCIssuer()); err != nil {
			return fmt.Errorf(
				"%w: le fournisseur OIDC ne répond pas à cette adresse d’émetteur", domain.ErrInvalid,
			)
		}

		return nil
	}

	changed := current.OIDCEnabled() || account.NormalizeEmail(current.AllowedGoogleEmail) != owner
	if h.accounts == nil || current.AuthDisabled || !changed {
		return nil
	}

	configured, err := h.accounts.HasPassword(ctx, owner)
	if err != nil {
		return err
	}

	if !configured {
		return fmt.Errorf(
			"%w: sans fournisseur OIDC, le propriétaire doit d’abord avoir un mot de passe", domain.ErrInvalid,
		)
	}

	return nil
}

func applySecret(update secretUpdate, current string) (string, error) {
	switch update.Mode {
	case secretModeKeep:
		return current, nil
	case "replace":
		if update.Value == "" {
			return "", errors.Join(
				domain.ErrInvalid,
				errors.New("la nouvelle valeur secrète est requise"),
			)
		}

		return update.Value, nil
	default:
		return "", errors.Join(
			domain.ErrInvalid,
			errors.New("le mode du secret doit être keep ou replace"),
		)
	}
}

func validSettingsOrigin(origin string, value settings.RuntimeSettings) bool {
	candidate, err := url.Parse(origin)
	if err != nil || candidate.Scheme == "" || candidate.Host == "" ||
		candidate.User != nil ||
		candidate.Path != "" ||
		candidate.RawQuery != "" ||
		candidate.Fragment != "" {
		return false
	}

	if candidate.Scheme == schemeHTTP &&
		(candidate.Hostname() == "localhost" || candidate.Hostname() == loopbackIPv4 || candidate.Hostname() == "::1") {
		return true
	}

	expected := value.PublicOrigin()

	return expected != "" && origin == expected
}
