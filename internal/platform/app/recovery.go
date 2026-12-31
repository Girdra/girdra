package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/config"
	platformmongo "girdra.dev/girdra/internal/platform/mongo"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"go.uber.org/fx"
)

const recoveryTimeout = 30 * time.Second

// ownerRecovery makes a password link for the owner, whoever runs it: the
// protection is the access to the server.
type ownerRecovery struct {
	settings settings.Repository
	accounts *account.Service
	audit    *securityaudit.Service
}

func (r ownerRecovery) print(ctx context.Context, out io.Writer) error {
	value, err := r.settings.Get(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return errors.New("this instance is not installed yet: there is no owner to recover")
	}

	if err != nil {
		return fmt.Errorf("read the settings: %w", err)
	}

	owner, origin := account.NormalizeEmail(value.AllowedGoogleEmail), value.PublicOrigin()
	if value.AuthDisabled || owner == "" || origin == "" {
		return errors.New("sign-in is disabled, or the settings lack the owner e-mail or the public domain")
	}

	const (
		action   = "account.password.recovery_command"
		resource = "password"
	)

	if err = r.audit.Record(ctx, owner, "server", action, resource, "started"); err != nil {
		return fmt.Errorf("record the security audit event: %w", err)
	}

	link, err := r.accounts.IssueLink(ctx, owner, account.PurposeRecovery, account.RecoveryTTL)
	if err != nil {
		_ = r.audit.Record(ctx, owner, "server", action, resource, "failure")

		return fmt.Errorf("create the link: %w", err)
	}

	_ = r.audit.Record(ctx, owner, "server", action, resource, "success")

	_, err = fmt.Fprintf(out, "Choose a new password for %s with this link.\n"+
		"It works once, until %s UTC:\n\n%s\n",
		owner, link.ExpiresAt.UTC().Format(time.DateTime), link.URL(origin))

	return err
}

// recoveryModule only opens the database: neither migrations, schedulers nor
// the HTTP server start, so that it can run beside the live instance.
func recoveryModule(run *ownerRecovery) fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Provide(
			config.Load,
			func() domain.Clock { return domain.UTCClock{} },
			platformmongo.NewDatabase,
			fx.Annotate(platformmongo.NewSettingsRepository, fx.As(new(settings.Repository))),
			fx.Annotate(platformmongo.NewAccountRepository, fx.As(new(account.Repository))),
			fx.Annotate(platformmongo.NewSecurityAuditRepository, fx.As(new(securityaudit.Repository))),
			account.NewService,
			securityaudit.NewService,
		),
		fx.Invoke(func(
			repository settings.Repository,
			accounts *account.Service,
			audit *securityaudit.Service,
		) {
			*run = ownerRecovery{settings: repository, accounts: accounts, audit: audit}
		}),
	)
}

// PrintRecoveryLink writes a single-use link that lets the owner choose a new
// password.
func PrintRecoveryLink(ctx context.Context, out io.Writer) (err error) {
	ctx, cancel := context.WithTimeout(ctx, recoveryTimeout)
	defer cancel()

	var recovery ownerRecovery

	application := fx.New(recoveryModule(&recovery))
	if err = application.Start(ctx); err != nil {
		return err
	}

	defer func() { err = errors.Join(err, application.Stop(ctx)) }()

	return recovery.print(ctx, out)
}
