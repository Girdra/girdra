package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

// ownerRecovery makes a password link for the owner, whoever runs it: the
// protection is the access to the server.
type ownerRecovery struct {
	settings settings.Repository
	accounts *account.Service
	audit    *securityaudit.Service
}

func newOwnerRecovery(
	repository settings.Repository,
	accounts *account.Service,
	audit *securityaudit.Service,
) ownerRecovery {
	return ownerRecovery{settings: repository, accounts: accounts, audit: audit}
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

// PrintRecoveryLink writes a single-use link that lets the owner choose a new
// password.
func PrintRecoveryLink(ctx context.Context, out io.Writer) error {
	return runMaintenance(ctx, newOwnerRecovery, func(ctx context.Context, recovery ownerRecovery) error {
		return recovery.print(ctx, out)
	})
}
