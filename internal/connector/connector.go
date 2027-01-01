// Package connector contains provider-neutral connector aggregates.
//
// A connector is a user or workspace scoped authorization to an external
// provider. Provider-specific adapters keep their SDKs and payloads outside
// this package; the connector itself only stores normalized configuration and
// the credentials managed by the persistence adapter.
package connector

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

type Status string

const ProviderGitHub = "github"

const (
	StatusPending Status = "pending"
	StatusActive  Status = "active"
	StatusError   Status = "error"
	StatusRevoked Status = "revoked"
)

type Scope string

const (
	ScopeUser      Scope = "user"
	ScopeWorkspace Scope = "workspace"
)

// Connector is deliberately provider-neutral. Config and Secrets are
// discriminated by Type/Provider and are interpreted only by their adapter.
// Secrets must never be serialized directly by an HTTP handler.
type Connector struct {
	ID        string
	OwnerID   string
	Workspace string
	Type      string
	Provider  string
	Scope     Scope
	Status    Status
	Config    map[string]string
	Secrets   map[string]string
	Version   uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Repository interface {
	Get(context.Context, string, string) (Connector, error)
	List(context.Context, string, string, bool) ([]Connector, error)
	Create(context.Context, Connector) error
	Save(context.Context, Connector, uint64) error
}

type ExternalFinder interface {
	FindByConfig(context.Context, string, string, string) ([]Connector, error)
}

var (
	ErrNotFound = errors.New("connector not found")
	ErrConflict = errors.New("connector version conflict")
	ErrInvalid  = errors.New("invalid connector")
)

func New(
	ownerID, workspace, connectorType, provider string,
	scope Scope,
	config, secrets map[string]string,
	now time.Time,
) (Connector, error) {
	value := Connector{
		ID:        newID(),
		OwnerID:   strings.TrimSpace(ownerID),
		Workspace: strings.TrimSpace(workspace),
		Type:      strings.TrimSpace(connectorType),
		Provider:  strings.TrimSpace(provider),
		Scope:     scope,
		Status:    StatusPending,
		Config:    cloneMap(config),
		Secrets:   cloneMap(secrets),
		Version:   1,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
	if err := value.Validate(); err != nil {
		return Connector{}, errors.Join(ErrInvalid, err)
	}

	return value, nil
}

func (c Connector) Validate() error {
	for label, value := range map[string]string{
		"owner id": c.OwnerID,
		"id":       c.ID,
		"type":     c.Type,
		"provider": c.Provider,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", label)
		}
	}

	switch c.Scope {
	case ScopeUser:
		if c.Workspace != "" {
			return errors.New("user connector cannot have a workspace")
		}
	case ScopeWorkspace:
		if strings.TrimSpace(c.Workspace) == "" {
			return errors.New("workspace connector requires a workspace")
		}
	default:
		return fmt.Errorf("unknown connector scope %q", c.Scope)
	}

	switch c.Status {
	case StatusPending, StatusActive, StatusError, StatusRevoked:
	default:
		return fmt.Errorf("unknown connector status %q", c.Status)
	}

	if c.Version == 0 {
		return errors.New("version must be positive")
	}

	if c.CreatedAt.IsZero() || c.UpdatedAt.IsZero() {
		return errors.New("connector dates are required")
	}

	if c.CreatedAt.Location() != time.UTC || c.UpdatedAt.Location() != time.UTC {
		return errors.New("connector dates must be UTC")
	}

	if c.ArchivedAt != nil && c.ArchivedAt.Location() != time.UTC {
		return errors.New("archivedAt must be UTC")
	}

	for key := range c.Config {
		lower := strings.ToLower(key)
		for _, forbidden := range []string{
			"secret", "token", "private", "password", "credential",
			"apikey", "authorization", "bearer", "cookie",
		} {
			if strings.Contains(lower, forbidden) {
				return fmt.Errorf("config key %q must be stored as a secret", key)
			}
		}
	}

	if c.Provider == ProviderGitHub {
		if err := validateGitHubConfig(c.Config); err != nil {
			return err
		}
	}

	return nil
}

func validateGitHubConfig(config map[string]string) error {
	if config["appId"] == "" && config["clientId"] == "" && config["callbackUrl"] == "" {
		return nil
	}

	for _, key := range []string{"appId", "clientId", "callbackUrl"} {
		if strings.TrimSpace(config[key]) == "" {
			return message.GitHubFieldRequired.New("field", key)
		}
	}

	callback, err := url.Parse(config["callbackUrl"])
	if err != nil || callback.Host == "" ||
		(callback.Path != "/api/github/callback" && callback.Path != "/api/sso/callback") ||
		callback.RawQuery != "" || callback.Fragment != "" {
		return message.GitHubCallbackInvalid.New()
	}

	if callback.Scheme != "https" &&
		(callback.Hostname() != "localhost" &&
			callback.Hostname() != "127.0.0.1" &&
			callback.Hostname() != "::1") {
		return message.GitHubCallbackHTTPS.New()
	}

	return nil
}

func (c Connector) AllowsRepository(repository string) bool {
	repository = strings.ToLower(strings.TrimSpace(repository))
	for allowed := range strings.SplitSeq(c.Config["repositories"], ",") {
		if strings.EqualFold(strings.TrimSpace(allowed), repository) {
			return true
		}
	}

	return false
}

func (c Connector) PublicConfig() map[string]string {
	allowed := map[string]struct{}{}

	if c.Provider == ProviderGitHub {
		for _, key := range []string{
			"appId", "clientId", "callbackUrl", "installationId",
			"accountLogin", "repositories", "repositoryInstallations", "repositoryListMappings",
			"installUrl", "manifestVersion", "manifestPending", "appSettingsUrl",
		} {
			allowed[key] = struct{}{}
		}
	}

	result := make(map[string]string, len(allowed))
	for key := range allowed {
		if value, ok := c.Config[key]; ok {
			result[key] = value
		}
	}

	return result
}

func (c *Connector) ArchiveAt(now time.Time) error {
	if c.ArchivedAt != nil {
		return ErrConflict
	}

	at := now.UTC()
	c.ArchivedAt = &at
	c.Status = StatusRevoked
	c.Version++
	c.UpdatedAt = at

	return nil
}

func (c *Connector) RestoreAt(now time.Time) error {
	if c.ArchivedAt == nil {
		return ErrConflict
	}

	at := now.UTC()
	c.ArchivedAt = nil
	c.Status = StatusPending
	c.Version++
	c.UpdatedAt = at

	return nil
}

func cloneMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(value))
	maps.Copy(result, value)

	return result
}

// newID is kept behind a function so the aggregate remains easy to exercise
// without a provider or persistence dependency.
func newID() string {
	return uuid.NewV7().String()
}

type Service struct {
	repository Repository
	clock      domain.Clock
	secrets    *SecretBox
}

func NewService(repository Repository, clock domain.Clock) *Service {
	return NewServiceWithSecretBox(repository, clock, nil)
}

func NewServiceWithSecretBox(
	repository Repository,
	clock domain.Clock,
	secrets *SecretBox,
) *Service {
	return &Service{repository: repository, clock: clock, secrets: secrets}
}

func (s *Service) List(
	ctx context.Context,
	owner, workspace string,
	archived bool,
) ([]Connector, error) {
	if strings.TrimSpace(owner) == "" {
		return nil, ErrInvalid
	}

	values, err := s.repository.List(ctx, owner, strings.TrimSpace(workspace), archived)
	if err != nil {
		return nil, err
	}

	for index := range values {
		if err := s.decryptSecrets(&values[index]); err != nil {
			return nil, err
		}
	}

	return values, nil
}

func (s *Service) AllowsRepository(
	ctx context.Context,
	installationID, repository string,
) (bool, error) {
	_, err := s.FindGitHubByInstallationRepository(ctx, installationID, repository)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return true, nil
}

func (s *Service) FindGitHubByInstallationRepository(
	ctx context.Context,
	installationID, repository string,
) (Connector, error) {
	values, err := s.FindGitHubCandidates(ctx, installationID, repository)
	if err != nil {
		return Connector{}, err
	}

	if len(values) == 0 {
		return Connector{}, ErrNotFound
	}

	return values[0], nil
}

func (s *Service) FindGitHubCandidates(
	ctx context.Context,
	installationID, repository string,
) ([]Connector, error) {
	finder, ok := s.repository.(ExternalFinder)
	if !ok {
		return nil, errors.New("connector external lookup is not configured")
	}

	installationID = strings.TrimSpace(installationID)

	values, err := finder.FindByConfig(ctx, ProviderGitHub, "installationId", installationID)
	if err != nil {
		return nil, err
	}

	// A connector that serves several installations flags each of them: its primary
	// installation is the only one in `installationId`.
	others, err := finder.FindByConfig(ctx, ProviderGitHub, GitHubInstallationFlag(installationID), "1")
	if err != nil {
		return nil, err
	}

	for _, other := range others {
		if !slices.ContainsFunc(values, func(value Connector) bool { return value.ID == other.ID }) {
			values = append(values, other)
		}
	}

	repository = strings.ToLower(strings.TrimSpace(repository))
	result := make([]Connector, 0, len(values))

	for _, value := range values {
		for _, allowed := range strings.Split(value.Config["repositories"], ",") {
			if strings.EqualFold(strings.TrimSpace(allowed), repository) &&
				value.Status == StatusActive &&
				value.ArchivedAt == nil {
				if err := s.decryptSecrets(&value); err != nil {
					return nil, err
				}

				result = append(result, value)

				break
			}
		}
	}

	return result, nil
}

func (s *Service) Get(ctx context.Context, owner, id string) (Connector, error) {
	value, err := s.repository.Get(ctx, owner, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return Connector{}, ErrNotFound
		}

		return Connector{}, err
	}

	if err := s.decryptSecrets(&value); err != nil {
		return Connector{}, err
	}

	return value, nil
}

func (s *Service) Verify(ctx context.Context, owner, id string) (Connector, error) {
	value, err := s.Get(ctx, owner, id)
	if err != nil {
		return Connector{}, err
	}

	if err := value.Validate(); err != nil {
		return Connector{}, errors.Join(ErrInvalid, err)
	}

	for name, secret := range value.Secrets {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(secret) == "" {
			return Connector{}, errors.Join(ErrInvalid, errors.New("connector secret is empty"))
		}
	}

	if value.Provider == ProviderGitHub {
		for _, name := range []string{"clientSecret", "webhookSecret"} {
			if strings.TrimSpace(value.Secrets[name]) == "" {
				return Connector{}, errors.Join(ErrInvalid, fmt.Errorf("GitHub secret %q is missing", name))
			}
		}
	}

	return value, nil
}

func (s *Service) Reencrypt(ctx context.Context, owner, workspace string) (int, error) {
	count := 0

	for _, archived := range []bool{false, true} {
		values, err := s.List(ctx, owner, workspace, archived)
		if err != nil {
			return count, err
		}

		for _, value := range values {
			if err := s.encryptSecrets(&value); err != nil {
				return count, err
			}

			if err := s.repository.Save(ctx, value, value.Version); err != nil {
				return count, err
			}

			count++
		}
	}

	return count, nil
}

// SecretsReady reports whether connector secrets can be encrypted with the
// current runtime settings. Flows that receive credentials they cannot ask
// for again (the GitHub App manifest) check it before they start.
func (s *Service) SecretsReady() error {
	if s.secrets == nil {
		return nil
	}

	_, err := s.secrets.Encrypt("readiness", "probe", "probe")

	return err
}

func (s *Service) Create(
	ctx context.Context,
	owner, workspace, connectorType, provider string,
	scope Scope,
	config, secrets map[string]string,
) (Connector, error) {
	value, err := New(
		owner,
		workspace,
		connectorType,
		provider,
		scope,
		config,
		secrets,
		s.clock.Now(),
	)
	if err != nil {
		return Connector{}, err
	}

	if err := s.encryptSecrets(&value); err != nil {
		return Connector{}, err
	}

	if err := s.repository.Create(ctx, value); err != nil {
		return Connector{}, err
	}

	if s.secrets != nil {
		value.Secrets, err = s.secrets.DecryptMap(value.ID, value.Secrets)
		if err != nil {
			return Connector{}, err
		}
	}

	return value, nil
}

func (s *Service) Update(
	ctx context.Context,
	owner, id string,
	expected uint64,
	workspace, connectorType, provider string,
	scope Scope,
	status Status,
	config map[string]string,
	secrets map[string]string,
) (Connector, error) {
	return s.update(ctx, owner, id, expected, workspace, connectorType, provider, scope, status, config, secrets, false)
}

func (s *Service) UpdateProvider(
	ctx context.Context,
	owner, id string,
	expected uint64,
	workspace, connectorType, provider string,
	scope Scope,
	status Status,
	config map[string]string,
	secrets map[string]string,
) (Connector, error) {
	return s.update(ctx, owner, id, expected, workspace, connectorType, provider, scope, status, config, secrets, true)
}

func (s *Service) update(
	ctx context.Context,
	owner, id string,
	expected uint64,
	workspace, connectorType, provider string,
	scope Scope,
	status Status,
	config map[string]string,
	secrets map[string]string,
	providerUpdate bool,
) (Connector, error) {
	current, err := s.Get(ctx, owner, id)
	if err != nil {
		return Connector{}, err
	}

	if current.Version != expected {
		return Connector{}, ErrConflict
	}

	if current.ArchivedAt != nil {
		return Connector{}, ErrNotFound
	}

	if !providerUpdate &&
		(strings.TrimSpace(workspace) != current.Workspace ||
			strings.TrimSpace(connectorType) != current.Type ||
			strings.TrimSpace(provider) != current.Provider ||
			scope != current.Scope) {
		return Connector{}, ErrInvalid
	}

	value := current
	value.Workspace = strings.TrimSpace(workspace)
	value.Type = strings.TrimSpace(connectorType)
	value.Provider = strings.TrimSpace(provider)
	value.Scope = scope

	if status == "" {
		status = current.Status
	}

	if !providerUpdate && status != current.Status {
		return Connector{}, ErrInvalid
	}

	value.Status = status

	mergedConfig := cloneMap(current.Config)

	for key, item := range config {
		if providerUpdate || !providerManagedConfigKey(value.Provider, key) {
			mergedConfig[key] = item
		}
	}

	value.Config = mergedConfig

	if secrets != nil {
		merged := cloneMap(current.Secrets)

		for key, item := range secrets {
			if providerUpdate || !providerManagedSecretKey(value.Provider, key) {
				merged[key] = item
			}
		}

		value.Secrets = merged
	}

	value.Version++
	value.UpdatedAt = s.clock.Now().UTC()

	if err := value.Validate(); err != nil {
		return Connector{}, errors.Join(ErrInvalid, err)
	}

	if err := s.encryptSecrets(&value); err != nil {
		return Connector{}, err
	}

	if err := s.repository.Save(ctx, value, expected); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return Connector{}, ErrConflict
		}

		return Connector{}, err
	}

	if s.secrets != nil {
		value.Secrets, err = s.secrets.DecryptMap(value.ID, value.Secrets)
		if err != nil {
			return Connector{}, err
		}
	}

	return value, nil
}

// githubInstallationFlagPrefix starts the config keys that flag each installation of a GitHub connector, so
// that a webhook finds the connector of any installation it serves.
const githubInstallationFlagPrefix = "installation_"

// GitHubInstallationFlag is the config key that marks an installation as served by a GitHub connector.
func GitHubInstallationFlag(installationID string) string {
	return githubInstallationFlagPrefix + installationID
}

// IsGitHubInstallationFlag reports whether a config key flags an installation.
func IsGitHubInstallationFlag(key string) bool {
	return strings.HasPrefix(key, githubInstallationFlagPrefix)
}

func providerManagedConfigKey(provider, key string) bool {
	return provider == ProviderGitHub &&
		(key == "installationId" || key == "accountLogin" ||
			IsGitHubInstallationFlag(key) || key == "repositoryInstallations" ||
			key == "repositories" || key == "repositoryListMappings" ||
			key == "repositoryStatusMappings" ||
			key == githubAccessExpiresAtKey)
}

func providerManagedSecretKey(provider, key string) bool {
	return provider == ProviderGitHub && (key == "accessToken" || key == "refreshToken")
}

// githubAccessExpiresAtKey stores when the GitHub App user token expires,
// so the API refreshes it before calling GitHub.
const githubAccessExpiresAtKey = "accessExpiresAt"

func (s *Service) encryptSecrets(value *Connector) error {
	if s.secrets == nil || len(value.Secrets) == 0 {
		return nil
	}

	encrypted, err := s.secrets.EncryptMap(value.ID, value.Secrets)
	if err != nil {
		return err
	}

	value.Secrets = encrypted

	return nil
}

func (s *Service) decryptSecrets(value *Connector) error {
	if s.secrets == nil || len(value.Secrets) == 0 {
		return nil
	}

	decrypted, err := s.secrets.DecryptMap(value.ID, value.Secrets)
	if err != nil {
		return err
	}

	value.Secrets = decrypted

	return nil
}

func (s *Service) Archive(
	ctx context.Context,
	owner, id string,
	expected uint64,
	restore bool,
) (Connector, error) {
	current, err := s.Get(ctx, owner, id)
	if err != nil {
		return Connector{}, err
	}

	if current.Version != expected {
		return Connector{}, ErrConflict
	}

	if restore {
		err = current.RestoreAt(s.clock.Now())
	} else {
		err = current.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return Connector{}, err
	}

	if err = s.encryptSecrets(&current); err != nil {
		return Connector{}, err
	}

	if err = s.repository.Save(ctx, current, expected); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return Connector{}, ErrConflict
		}

		return Connector{}, err
	}

	if s.secrets != nil {
		current.Secrets, err = s.secrets.DecryptMap(current.ID, current.Secrets)
		if err != nil {
			return Connector{}, err
		}
	}

	return current, nil
}
