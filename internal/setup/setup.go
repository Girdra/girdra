// Package setup installs an empty instance: it creates the owner's account and
// the first settings, once.
package setup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
	"sync"

	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/starter"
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

// StarterContent gives the new owner a first space and list.
type StarterContent interface {
	Install(ctx context.Context, owner string, options starter.Options) (starter.Result, error)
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
	// SampleData adds example items to the starter content.
	SampleData bool
}

// Service installs the instance. The setup code only lives in memory and in the
// log: whoever reads the log controls the server.
type Service struct {
	repository Repository
	accounts   *account.Service
	settings   *settings.Service
	controller *settings.Controller
	content    StarterContent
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
	content StarterContent,
	audit *securityaudit.Service,
	logger *zap.Logger,
	options Options,
) *Service {
	return &Service{
		repository: repository, accounts: accounts, settings: configuration,
		controller: controller, content: content, audit: audit, logger: logger, options: options,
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
		return message.SetupEmailTaken.As(domain.ErrInvalid)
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

	// The setup is closed already: a failure leaves an empty instance that works,
	// and a browser that goes away must not interrupt the installation.
	if _, err = s.content.Install(
		context.WithoutCancel(ctx), value.AllowedGoogleEmail, starter.Options{SampleData: request.SampleData},
	); err != nil {
		s.logger.Error("install the starter content", zap.Error(err))
	}

	s.logger.Info("Girdra is set up", zap.String("public_address", value.PublicOrigin()))

	return nil
}

func (s *Service) firstSettings(request Request) (settings.RuntimeSettings, error) {
	address, err := ParsePublicAddress(request.PublicAddress, s.options.AllowInsecureHTTP)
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
