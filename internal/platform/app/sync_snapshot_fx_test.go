package app

import (
	"testing"

	"go.girdra.dev/girdra/internal/platform/api"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	"go.girdra.dev/girdra/internal/productivity"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestSyncSnapshotFxGraphResolvesConcreteDependencies(t *testing.T) {
	err := fx.ValidateApp(
		fx.Provide(
			func() *api.Handler { return nil },
			func() *platformmongo.SyncJournal { return nil },
			func() *productivity.OrganizationService { return nil },
			zap.NewNop,
			NewSyncSnapshotRefresher,
		),
		fx.Invoke(api.ConfigureSyncSnapshot),
	)
	if err != nil {
		t.Fatalf("validate snapshot Fx graph: %v", err)
	}
}
