package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
)

type addressUsage interface {
	Count(ctx context.Context, now time.Time) (platformmongo.AddressUsage, error)
}

// publicAddress shows and corrects the address of the instance, which nobody
// can do from a browser when a wrong one prevents the sign-in.
type publicAddress struct {
	repository settings.Repository
	service    *settings.Service
	usage      addressUsage
	audit      *securityaudit.Service
	config     config.Config
}

func newPublicAddress(
	repository settings.Repository,
	service *settings.Service,
	usage addressUsage,
	audit *securityaudit.Service,
	cfg config.Config,
) publicAddress {
	return publicAddress{repository: repository, service: service, usage: usage, audit: audit, config: cfg}
}

// PrintPublicAddress writes the public address of the instance.
func PrintPublicAddress(ctx context.Context, out io.Writer) error {
	return runMaintenance(ctx, newPublicAddress, func(ctx context.Context, command publicAddress) error {
		return command.print(ctx, out)
	})
}

// ChangePublicAddress stores another public address, then writes what the owner
// has to do next.
func ChangePublicAddress(ctx context.Context, out io.Writer, address string) error {
	return runMaintenance(ctx, newPublicAddress, func(ctx context.Context, command publicAddress) error {
		return command.change(ctx, out, address)
	})
}

func (p publicAddress) current(ctx context.Context) (settings.RuntimeSettings, error) {
	value, err := p.repository.Get(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return value, errors.New("this instance is not set up yet: enter its public address in the setup screen")
	}

	if err != nil {
		return value, fmt.Errorf("read the settings: %w", err)
	}

	return value, nil
}

func (p publicAddress) print(ctx context.Context, out io.Writer) error {
	value, err := p.current(ctx)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(out, value.PublicOrigin())

	return err
}

func (p publicAddress) change(ctx context.Context, out io.Writer, raw string) error {
	former, err := p.current(ctx)
	if err != nil {
		return err
	}

	address, err := setup.ParsePublicAddress(raw, p.config.AllowInsecureHTTP)
	if err != nil {
		return refusedAddress(err)
	}

	if former.PublicOrigin() == address.String() {
		_, err = fmt.Fprintf(out, "The public address is already %s: nothing changed.\n", address)

		return err
	}

	next := former.WithPublicAddress(address)
	if next.MCPEnabled && address.Scheme != "https" && p.config.Production() {
		return refusedAddress(errors.New(
			"the MCP server is on and needs HTTPS. Use an https:// address, or turn the MCP server off in the settings first",
		))
	}

	usage, err := p.usage.Count(ctx, time.Now())
	if err != nil {
		return fmt.Errorf("look for what uses the public address: %w", err)
	}

	if err = p.save(ctx, next); err != nil {
		return err
	}

	_, err = fmt.Fprintf(out, "The public address is now %s (it was %s).\n"+
		"No restart is needed: the running API applies it within a few seconds.\n",
		address, former.PublicOrigin())
	if warnings := addressWarnings(former, next, usage); err == nil && len(warnings) > 0 {
		_, err = fmt.Fprintf(out, "\nWhat you have to do:\n- %s\n", strings.Join(warnings, "\n- "))
	}

	return err
}

func (p publicAddress) save(ctx context.Context, next settings.RuntimeSettings) error {
	const (
		action   = "settings.update"
		resource = "public address"
	)

	if err := p.audit.Record(ctx, next.AllowedGoogleEmail, "server", action, resource, "started"); err != nil {
		return fmt.Errorf("record the security audit event: %w", err)
	}

	// The version comparison refuses to overwrite a change made meanwhile.
	if _, err := p.service.Save(ctx, p.config.Environment, next); err != nil {
		_ = p.audit.Record(ctx, next.AllowedGoogleEmail, "server", action, resource, "failure")

		switch {
		case errors.Is(err, domain.ErrConflict):
			return errors.New(
				"someone changed the settings at the same time. Nothing changed here: run the command again",
			)
		case errors.Is(err, domain.ErrInvalid):
			return refusedAddress(err)
		default:
			return fmt.Errorf("save the public address: %w", err)
		}
	}

	_ = p.audit.Record(ctx, next.AllowedGoogleEmail, "server", action, resource, "success")

	return nil
}

func refusedAddress(err error) error {
	return fmt.Errorf("address refused, nothing changed: %s", domain.Detail(err).Message)
}

// addressWarnings lists what this instance uses and that the new address breaks.
func addressWarnings(former, next settings.RuntimeSettings, usage platformmongo.AddressUsage) []string {
	var (
		warnings   []string
		origin     = next.PublicOrigin()
		overHTTP   = strings.HasPrefix(origin, "http://")
		hostChange = !strings.EqualFold(former.AppDomain, next.AppDomain)
	)

	warn := func(applies bool, format string, values ...any) {
		if applies {
			warnings = append(warnings, fmt.Sprintf(format, values...))
		}
	}

	warn(hostChange, "Everyone has to sign in again, at the new address.")
	warn(usage.Passkeys > 0 && overHTTP,
		"Passkeys (%d) need HTTPS and do not work at this address. Sign in with a password; "+
			"the recovery-link command gives the owner a new one.", usage.Passkeys)
	warn(usage.Passkeys > 0 && hostChange && !overHTTP,
		"Passkeys (%d) only work at the host name where they were added. Sign in with a password, delete them and "+
			"add new ones; the recovery-link command gives the owner a new password.", usage.Passkeys)
	warn(next.OIDCEnabled() && !overHTTP && next.GoogleRedirectURL != former.GoogleRedirectURL,
		"OIDC sign-in: declare the redirect address %s at your provider. Sign in with a password until then.",
		next.GoogleRedirectURL)
	warn(
		next.OIDCEnabled() && overHTTP,
		"OIDC sign-in needs HTTPS and does not work at this address. Sign in with a password.",
	)
	warn(next.MCPEnabled && next.MCPPublicBaseURL != former.MCPPublicBaseURL,
		"MCP: connect your assistants again, to %s/mcp.", next.MCPPublicBaseURL)
	warn(next.MCPEnabled && slices.Contains(next.MCPAllowedOrigins, former.PublicOrigin()),
		"MCP: replace %s with %s in the allowed origins of the settings.", former.PublicOrigin(), origin)
	warn(usage.Applications > 0 && hostChange,
		"Applications that sign in with Girdra (%d) need HTTPS: replace their OIDC issuer with https://%s.",
		usage.Applications, next.AppDomain)
	warn(
		usage.GitHubConnectors > 0 && hostChange,
		"GitHub connectors (%d): on GitHub, replace the host name in the webhook, callback and setup addresses of the App. "+
			"Then replace it in the callback address of the connector, in Girdra.",
		usage.GitHubConnectors,
	)
	warn(
		usage.PasswordLinks > 0,
		"Invitation and password links already sent (%d) open the former address: create new ones.",
		usage.PasswordLinks,
	)
	warn(usage.CalendarFeeds > 0,
		"Calendar subscriptions (%d): replace the start of their address with %s in each calendar app.",
		usage.CalendarFeeds, origin)
	warn(usage.PushSubscriptions > 0,
		"Push notifications (%d) need HTTPS: turn them on again on each device, at the new address.",
		usage.PushSubscriptions)

	return warnings
}
