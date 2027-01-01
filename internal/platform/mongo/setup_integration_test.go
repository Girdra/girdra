package mongo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// openSetup starts the setup as one API process does, and returns its code.
func openSetup(t *testing.T, db *Database) (*setup.Service, string) {
	t.Helper()

	configuration := settings.NewService(NewSettingsRepository(db), domain.UTCClock{})

	controller := settings.NewController(
		configuration, auth.NewBuilder(config.Config{Environment: "production"}), zap.NewNop(), "production",
	)
	if err := controller.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}

	accounts, err := account.NewService(NewAccountRepository(db), domain.UTCClock{})
	if err != nil {
		t.Fatal(err)
	}

	core, logs := observer.New(zapcore.WarnLevel)
	service := setup.NewService(
		NewSetupRepository(db), accounts, configuration, controller, newStarterService(db),
		securityaudit.NewService(NewSecurityAuditRepository(db)), zap.New(core),
		setup.Options{Environment: "production"},
	)
	service.Open()

	entries := logs.FilterMessageSnippet("setup code").All()
	if len(entries) != 1 {
		t.Fatalf("codes in the log = %d", len(entries))
	}

	return service, entries[0].Message[strings.LastIndex(entries[0].Message, " ")+1:]
}

func countDocuments(t *testing.T, db *Database, collection string) int64 {
	t.Helper()

	count, err := db.DB.Collection(collection).CountDocuments(t.Context(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}

	return count
}

func TestConcurrentSetupsCreateOneOwner(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	// Two API processes, each with its own code and several requests at once.
	type installer struct {
		service *setup.Service
		code    string
	}

	var installers []installer

	for range 2 {
		service, code := openSetup(t, db)
		installers = append(installers, installer{service, code})
	}

	var (
		group     sync.WaitGroup
		mu        sync.Mutex
		installed []string
	)

	for index := range 8 {
		group.Go(func() {
			email := fmt.Sprintf("owner%d@example.com", index)
			chosen := installers[index%len(installers)]

			err := chosen.service.Complete(ctx, setup.Request{
				Code: chosen.code, Email: email, Password: "a long enough password",
				PublicAddress: "https://girdra.example.com", SampleData: true,
			})

			mu.Lock()
			defer mu.Unlock()

			if err == nil {
				installed = append(installed, email)
			} else if !errors.Is(err, setup.ErrClosed) {
				t.Errorf("setup %d: %v", index, err)
			}
		})
	}

	group.Wait()

	if len(installed) != 1 {
		t.Fatalf("installations = %v", installed)
	}

	if accounts, stored := countDocuments(
		t,
		db,
		accountsCollection,
	), countDocuments(
		t,
		db,
		"settings",
	); accounts != 1 ||
		stored != 1 {
		t.Fatalf("accounts = %d, settings = %d", accounts, stored)
	}

	value, err := NewSettingsRepository(db).Get(ctx)
	if err != nil || value.AllowedGoogleEmail != installed[0] {
		t.Fatalf("owner = %q, %v; want %q", value.AllowedGoogleEmail, err, installed[0])
	}

	for collection, want := range map[string]int64{
		"organization_spaces": 1, "organization_lists": 1, "organization_items": 5,
	} {
		if count := countDocuments(t, db, collection); count != want {
			t.Errorf("%s = %d, want %d", collection, count, want)
		}
	}

	for _, current := range installers {
		if current.service.Required() {
			t.Error("a process still accepts a setup")
		}
	}
}

func TestSetupStoresNothingWithoutAnOwner(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	failure := errors.New("no owner")

	err := NewSetupRepository(
		db,
	).Install(ctx, settings.RuntimeSettings{}, func(context.Context) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("install = %v", err)
	}

	if count := countDocuments(t, db, "settings"); count != 0 {
		t.Fatalf("settings = %d", count)
	}
}

func TestSettingsKeyIsCreatedOnceThenRequired(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	path := filepath.Join(t.TempDir(), "keys", "settings.key")

	// Several processes start together on an empty volume.
	const processes = 8

	databases := make([]*Database, processes)

	var group sync.WaitGroup

	for index := range processes {
		databases[index] = &Database{Client: db.Client, DB: db.DB, settingsCipher: &settingsCipher{}}

		group.Go(func() {
			if err := databases[index].unlockSettings(ctx, path); err != nil {
				t.Errorf("process %d: %v", index, err)
			}
		})
	}

	group.Wait()

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file = %v, %v", info, err)
	}

	if entries, readErr := os.ReadDir(filepath.Dir(path)); readErr != nil || len(entries) != 1 {
		t.Fatalf("files beside the key = %v, %v", entries, readErr)
	}

	// Every process must read what another one wrote.
	value := settings.RuntimeSettings{AllowedGoogleEmail: "owner@example.com", SessionSecret: "secret"}
	if _, err = NewSettingsRepository(databases[0]).Save(ctx, value); err != nil {
		t.Fatal(err)
	}

	for index, current := range databases {
		if stored, getErr := NewSettingsRepository(
			current,
		).Get(ctx); getErr != nil ||
			stored.SessionSecret != "secret" {
			t.Fatalf("process %d uses another key: %v", index, getErr)
		}
	}

	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}

	err = db.unlockSettings(ctx, path)
	if err == nil || !strings.Contains(err.Error(), "restore this file from your backup") {
		t.Fatalf("a missing key gives %v", err)
	}

	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a lost key was replaced: %v", err)
	}
}
