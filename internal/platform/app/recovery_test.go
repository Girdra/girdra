package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/fx"
)

type recoverySettings struct {
	settings.Repository

	value settings.RuntimeSettings
	err   error
}

func (r recoverySettings) Get(context.Context) (settings.RuntimeSettings, error) {
	return r.value, r.err
}

type recoveryAudit struct{ events []securityaudit.Event }

func (r *recoveryAudit) Create(_ context.Context, event securityaudit.Event) error {
	r.events = append(r.events, event)

	return nil
}

func (r *recoveryAudit) List(context.Context, string, securityaudit.Filter) ([]securityaudit.Event, error) {
	return r.events, nil
}

func TestRecoveryGraph(t *testing.T) {
	if err := fx.ValidateApp(maintenanceModule(newOwnerRecovery, &ownerRecovery{})); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryLinkOpensTheOwnerAccount(t *testing.T) {
	accounts, err := account.NewService(accounttest.NewRepository(), domain.UTCClock{})
	if err != nil {
		t.Fatal(err)
	}

	audit := &recoveryAudit{}
	recovery := ownerRecovery{
		settings: recoverySettings{value: settings.RuntimeSettings{
			AllowedGoogleEmail: "Owner@example.com", AppDomain: "girdra.example",
		}},
		accounts: accounts, audit: securityaudit.NewService(audit),
	}

	var out bytes.Buffer
	if err = recovery.print(t.Context(), &out); err != nil {
		t.Fatal(err)
	}

	_, token, found := strings.Cut(strings.TrimSpace(out.String()), "https://girdra.example/set-password#")
	if !found {
		t.Fatalf("output = %q", out.String())
	}

	link, err := accounts.RedeemLink(t.Context(), token, "a long enough password")
	if err != nil || link.Email != "owner@example.com" {
		t.Fatalf("link = %+v, %v", link, err)
	}

	if len(audit.events) != 2 || audit.events[1].Outcome != "success" {
		t.Fatalf("events = %+v", audit.events)
	}

	recovery.settings = recoverySettings{err: domain.ErrNotFound}
	if err = recovery.print(t.Context(), &out); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("missing settings: %v", err)
	}

	recovery.settings = recoverySettings{value: settings.RuntimeSettings{AuthDisabled: true}}
	if err = recovery.print(t.Context(), &out); err == nil {
		t.Fatal("a link was made while the sign-in is disabled")
	}
}
