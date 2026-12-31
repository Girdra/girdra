package metrics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Run serves the metrics on their own port. It does nothing when metrics are
// disabled; a port that cannot be opened stops the start with a clear error.
func Run(lc fx.Lifecycle, registry *Registry, logger *zap.Logger) {
	if registry == nil {
		return
	}

	server := &http.Server{
		Handler:           registry.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":"+registry.port)
			if err != nil {
				return fmt.Errorf(
					"metrics cannot listen on port %s, choose a free port with METRICS_PORT: %w",
					registry.port,
					err,
				)
			}

			logger.Info("metrics server starting", zap.String("address", listener.Addr().String()))

			go func() {
				if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logger.Error("metrics server stopped unexpectedly", zap.Error(err))
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error { return server.Shutdown(ctx) },
	})
}
