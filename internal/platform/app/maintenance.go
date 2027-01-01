package app

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/fx"
)

const maintenanceTimeout = 30 * time.Second

// maintenanceModule builds the command that constructor returns. It only opens
// the database: neither migrations, schedulers nor the HTTP server start, so
// that it can run beside the live instance.
func maintenanceModule(constructor, command any) fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Provide(
			config.Load,
			func() domain.Clock { return domain.UTCClock{} },
			platformmongo.NewDatabase,
			fx.Annotate(platformmongo.NewSettingsRepository, fx.As(new(settings.Repository))),
			fx.Annotate(platformmongo.NewAccountRepository, fx.As(new(account.Repository))),
			fx.Annotate(platformmongo.NewSecurityAuditRepository, fx.As(new(securityaudit.Repository))),
			fx.Annotate(platformmongo.NewAddressUsageRepository, fx.As(new(addressUsage))),
			settings.NewService,
			account.NewService,
			securityaudit.NewService,
			constructor,
		),
		fx.Populate(command),
	)
}

// runMaintenance runs one maintenance command.
func runMaintenance[T any](
	ctx context.Context,
	constructor any,
	run func(context.Context, T) error,
) (err error) {
	ctx, cancel := context.WithTimeout(ctx, maintenanceTimeout)
	defer cancel()

	var command T

	application := fx.New(maintenanceModule(constructor, &command))
	if err = application.Start(ctx); err != nil {
		return err
	}

	defer func() { err = errors.Join(err, application.Stop(ctx)) }()

	return run(ctx, command)
}
