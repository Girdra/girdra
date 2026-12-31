// Package setup installs an empty instance: it creates the owner's account and
// the first settings, once.
package setup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"sync"

	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

var (
	// ErrClosed means that the instance is already installed.
	ErrClosed = errors.New("the setup is closed")
	// ErrWrongCode refuses a setup code.
	ErrWrongCode = errors.New("wrong setup code")
)

// Repository stores the installation.
type Repository interface {
	// Install stores the settings and runs createOwner in the same transaction.
	// It fails with ErrClosed when the instance already has settings.
	Install(ctx context.Context, value settings.RuntimeSettings, createOwner func(context.Context) error) error
}

// Options come from the environment of the process.
type Options struct {
	Environment       string
	AllowInsecureHTTP bool
	SettingsKeyFile   string
}

// Request is what the person who installs Girdra sends.
type Request struct {
	Code          string
	Email         string
	Password      string
	PublicAddress string
}

// Service installs the instance. The setup code only lives in memory and in the
// log: whoever reads the log controls the server.
type Service struct {
	repository Repository
	accounts   *account.Service
	settings   *settings.Service
	controller *settings.Controller
	audit      *securityaudit.Service
	logger     *zap.Logger
	options    Options

	mu   sync.Mutex
	code string
}

func NewService(
	repository Repository,
	accounts *account.Service,
	configuration *settings.Service,
	controller *settings.Controller,
	audit *securityaudit.Service,
	logger *zap.Logger,
	options Options,
) *Service {
	return &Service{
		repository: repository, accounts: accounts, settings: configuration,
		controller: controller, audit: audit, logger: logger, options: options,
	}
}

// Open makes a setup code and logs it when the instance is not installed.
func (s *Service) Open() {
	if !s.missingSettings() {
		return
	}

	code := rand.Text()

	s.mu.Lock()
	s.code = code
	s.mu.Unlock()

	s.logger.Warn("Back up the settings key file: the stored secrets cannot be read without it",
		zap.String("file", s.options.SettingsKeyFile))
	s.logger.Warn("Girdra is not set up yet. Open it in a browser and enter this setup code: " + code)
}

// Required reports whether the instance waits for its installation.
func (s *Service) Required() bool { return s.currentCode() != "" }

// Complete installs the instance. Nothing is stored unless everything is valid,
// and the setup code stays usable after a refused value.
func (s *Service) Complete(ctx context.Context, request Request) error {
	if err := s.checkCode(request.Code); err != nil {
		return err
	}

	value, err := s.firstSettings(request)
	if err != nil {
		return err
	}

	err = s.repository.Install(ctx, value, func(ctx context.Context) error {
		return s.accounts.Create(ctx, request.Email, request.Password)
	})
	if errors.Is(err, ErrClosed) {
		s.activate(ctx)

		return err
	}

	if errors.Is(err, domain.ErrConflict) {
		return fmt.Errorf("%w: this e-mail address already has an account in the database", domain.ErrInvalid)
	}

	if err != nil {
		return err
	}

	s.activate(ctx)

	if err = s.audit.Record(
		ctx,
		value.AllowedGoogleEmail,
		"server",
		"instance.setup",
		"instance",
		"success",
	); err != nil {
		s.logger.Warn("record the setup in the security audit", zap.Error(err))
	}

	// The starter content (space, list, types) is installed here: the owner
	// exists and the settings are active. A failure must only be logged, since
	// the setup is already closed.

	s.logger.Info("Girdra is set up", zap.String("public_address", value.PublicOrigin()))

	return nil
}

func (s *Service) firstSettings(request Request) (settings.RuntimeSettings, error) {
	address, err := parsePublicAddress(request.PublicAddress, s.options.AllowInsecureHTTP)
	if err != nil {
		return settings.RuntimeSettings{}, err
	}

	sessionSecret, err := settings.NewSecret()
	if err != nil {
		return settings.RuntimeSettings{}, err
	}

	connectorSecret, err := settings.NewSecret()
	if err != nil {
		return settings.RuntimeSettings{}, err
	}

	return s.settings.Prepare(s.options.Environment, settings.RuntimeSettings{
		AllowedGoogleEmail:        account.NormalizeEmail(request.Email),
		AppDomain:                 address.Hostname(),
		MCPPublicBaseURL:          address.String(),
		SessionSecret:             sessionSecret,
		ConnectorEncryptionSecret: connectorSecret,
	})
}

// activate closes the setup for good in this process and loads the stored
// settings. The controller tries again by itself when the database fails.
func (s *Service) activate(ctx context.Context) {
	s.mu.Lock()
	s.code = ""
	s.mu.Unlock()

	if err := s.controller.Refresh(ctx); err != nil {
		s.logger.Warn("the first settings are stored but not active yet", zap.Error(err))
	}
}

func (s *Service) missingSettings() bool {
	snapshot := s.controller.Current()

	return snapshot != nil && snapshot.State.SetupRequired
}

// currentCode is empty once the instance is installed, here or by another process.
func (s *Service) currentCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.code != "" && !s.missingSettings() {
		s.code = ""
	}

	return s.code
}

func (s *Service) checkCode(value string) error {
	code := s.currentCode()
	if code == "" {
		return ErrClosed
	}

	// Hashes have the same length whatever was sent.
	expected := sha256.Sum256([]byte(code))
	received := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(value))))

	if subtle.ConstantTimeCompare(expected[:], received[:]) != 1 {
		return ErrWrongCode
	}

	return nil
}
