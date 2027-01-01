package app

import (
	"testing"

	"go.girdra.dev/girdra/internal/platform/api"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestSyncEventStreamFxGraphResolvesConcreteDependencies(t *testing.T) {
	err := fx.ValidateApp(
		fx.Provide(
			func() *api.Handler { return nil },
			func() *platformmongo.Database { return nil },
			zap.NewNop,
			NewSyncWakeupHub,
			NewSyncEventStreamer,
		),
		fx.Invoke(
			api.ConfigureSyncEventStream,
			RunSyncEventStreamer,
		),
	)
	if err != nil {
		t.Fatalf("validate sync event stream Fx graph: %v", err)
	}
}
