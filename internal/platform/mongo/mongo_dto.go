package mongo

import (
	"time"
)

type oauthClientDTO struct {
	Kind         string     `bson:"kind"`
	ID           string     `bson:"id"`
	Name         string     `bson:"name"`
	RedirectURIs []string   `bson:"redirect_uris"`
	CreatedAt    time.Time  `bson:"created_at"`
	ArchivedAt   *time.Time `bson:"archived_at,omitempty"`
}

type oauthCodeDTO struct {
	Kind            string     `bson:"kind"`
	Hash            string     `bson:"hash"`
	ClientID        string     `bson:"client_id"`
	RedirectURI     string     `bson:"redirect_uri"`
	Challenge       string     `bson:"challenge"`
	Resource        string     `bson:"resource"`
	Subject         string     `bson:"subject"`
	Scopes          []string   `bson:"scopes"`
	ExpiresAt       time.Time  `bson:"expires_at"`
	CreatedAt       time.Time  `bson:"created_at"`
	ArchivedAt      *time.Time `bson:"archived_at,omitempty"`
	GrantGeneration uint64     `bson:"grant_generation"`
}

type oauthTokenDTO struct {
	Hash            string     `bson:"hash"`
	ClientID        string     `bson:"client_id"`
	Subject         string     `bson:"subject"`
	Resource        string     `bson:"resource"`
	FamilyID        string     `bson:"family_id"`
	Kind            string     `bson:"kind"`
	Scopes          []string   `bson:"scopes"`
	ExpiresAt       time.Time  `bson:"expires_at"`
	CreatedAt       time.Time  `bson:"created_at"`
	ArchivedAt      *time.Time `bson:"archived_at,omitempty"`
	GrantGeneration uint64     `bson:"grant_generation"`
}

type oauthGrantGenerationDTO struct {
	Kind       string `bson:"kind"`
	Subject    string `bson:"subject"`
	ClientID   string `bson:"client_id"`
	Generation uint64 `bson:"generation"`
}

type refreshTokenDTO struct {
	Kind             string     `bson:"kind"`
	ID               string     `bson:"id"`
	FamilyID         string     `bson:"family_id"`
	UserEmail        string     `bson:"user_email"`
	UserName         string     `bson:"user_name,omitempty"`
	UserPicture      string     `bson:"user_picture,omitempty"`
	TokenHash        string     `bson:"token_hash"`
	IssuedAt         time.Time  `bson:"issued_at"`
	LastUsedAt       time.Time  `bson:"last_used_at"`
	ExpiresAt        time.Time  `bson:"expires_at"`
	AuthGeneration   uint64     `bson:"auth_generation"`
	RevokedAt        *time.Time `bson:"revoked_at,omitempty"`
	ReplacedBy       string     `bson:"replaced_by,omitempty"`
	Device           string     `bson:"device,omitempty"`
	ApproxIP         string     `bson:"approx_ip,omitempty"`
	DeviceKey        string     `bson:"device_key,omitempty"`
	SessionStartedAt time.Time  `bson:"session_started_at,omitempty"`
	AuthenticatedAt  time.Time  `bson:"authenticated_at,omitempty"`
}

type settingsDTO struct {
	SealedSecrets                    string            `bson:"sealed_secrets,omitempty"`
	Type                             string            `bson:"type,omitempty"`
	DocumentID                       string            `bson:"document_id,omitempty"`
	OIDCIssuer                       string            `bson:"oidc_issuer,omitempty"`
	GoogleClientID                   string            `bson:"google_client_id"`
	GoogleClientSecret               string            `bson:"google_client_secret"`
	GoogleRedirectURL                string            `bson:"google_redirect_url"`
	AllowedGoogleEmail               string            `bson:"allowed_google_email"`
	SessionSecret                    string            `bson:"session_secret"`
	AppDomain                        string            `bson:"app_domain"`
	AuthDisabled                     bool              `bson:"auth_disabled"`
	MCPEnabled                       bool              `bson:"mcp_enabled"`
	MCPPublicBaseURL                 string            `bson:"mcp_public_base_url"`
	MCPAllowedOrigins                []string          `bson:"mcp_allowed_origins"`
	MCPAccessTokenTTLSeconds         uint64            `bson:"mcp_access_token_ttl_seconds"`
	MCPCodeTTLSeconds                uint64            `bson:"mcp_code_ttl_seconds"`
	MCPRefreshTokenTTLSeconds        uint64            `bson:"mcp_refresh_token_ttl_seconds"`
	MCPSessionTimeoutSeconds         uint64            `bson:"mcp_session_timeout_seconds"`
	ObjectStorageEnabled             bool              `bson:"object_storage_enabled"`
	ObjectStorageEndpoint            string            `bson:"object_storage_endpoint"`
	ObjectStorageRegion              string            `bson:"object_storage_region"`
	ObjectStorageBucket              string            `bson:"object_storage_bucket"`
	ObjectStoragePrefix              string            `bson:"object_storage_prefix"`
	ObjectStorageAccessKeyID         string            `bson:"object_storage_access_key_id"`
	ObjectStorageSecretKey           string            `bson:"object_storage_secret_key"`
	ObjectStorageUsePathStyle        bool              `bson:"object_storage_use_path_style"`
	ConnectorEncryptionSecret        string            `bson:"connector_encryption_secret"`
	ConnectorEncryptionSecretVersion uint64            `bson:"connector_encryption_secret_version"`
	ConnectorEncryptionKeys          map[string]string `bson:"connector_encryption_keys"`

	WebPushEnabled           bool      `bson:"web_push_enabled"`
	WebPushSubject           string    `bson:"web_push_subject"`
	WebPushPublicKey         string    `bson:"web_push_public_key"`
	WebPushPrivateKey        string    `bson:"web_push_private_key"`
	MigrationAlertsEnabled   bool      `bson:"migration_alerts_enabled"`
	SMTPHost                 string    `bson:"smtp_host"`
	SMTPPort                 int       `bson:"smtp_port"`
	SMTPUseTLS               bool      `bson:"smtp_use_tls"`
	SMTPUseStartTLS          bool      `bson:"smtp_use_start_tls"`
	SMTPUsername             string    `bson:"smtp_username"`
	SMTPPassword             string    `bson:"smtp_password"`
	SMTPFrom                 string    `bson:"smtp_from"`
	MigrationAlertRecipients []string  `bson:"migration_alert_recipients"`
	Version                  uint64    `bson:"version"`
	UpdatedAt                time.Time `bson:"updated_at"`
}

type optionDTO struct {
	OwnerID    string     `bson:"owner_id"`
	ID         string     `bson:"id"`
	Type       string     `bson:"type"`
	Label      string     `bson:"label"`
	Order      int        `bson:"order"`
	Active     bool       `bson:"active"`
	Version    uint64     `bson:"version"`
	ArchivedAt *time.Time `bson:"archived_at,omitempty"`
	CreatedAt  time.Time  `bson:"created_at"`
	UpdatedAt  time.Time  `bson:"updated_at"`
}

type attachmentDTO struct {
	ID        string `bson:"id"`
	OwnerID   string `bson:"owner_id,omitempty"`
	OwnerType string `bson:"owner_type"`
	ItemID    string `bson:"item_id,omitempty"`
	// StorageBackend is absent from attachments older than disk storage: they are all on S3.
	StorageBackend   string     `bson:"storage_backend,omitempty"`
	ObjectKey        string     `bson:"object_key"`
	OriginalFilename string     `bson:"original_filename"`
	ContentType      string     `bson:"content_type"`
	SizeBytes        int64      `bson:"size_bytes"`
	SHA256           string     `bson:"sha256"`
	Version          uint64     `bson:"version"`
	ArchivedAt       *time.Time `bson:"archived_at,omitempty"`
	CreatedAt        time.Time  `bson:"created_at"`
	UpdatedAt        time.Time  `bson:"updated_at"`
}
