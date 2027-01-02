package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDotenv(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func lookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]

		return value, ok
	}
}

func TestLoadFromOldGirdraDotenvShape(t *testing.T) {
	path := writeDotenv(
		t,
		"APP_ENV=development\nAPP_PORT=9000\nMONGO_HOST=127.0.0.1\nMONGO_PORT=27018\nMONGO_DATABASE=girdra_dev\nMONGO_APP_USERNAME=girdra_app\nMONGO_APP_PASSWORD=girdra_password\nGOOGLE_CLIENT_ID=ignored\n",
	)

	cfg, err := LoadFrom(path, lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G101: fixture credentials for a local development URI.
	if cfg.Environment != "development" || cfg.Port != "9000" ||
		cfg.MongoDatabase != "girdra_dev" ||
		cfg.MongoURI != "mongodb://girdra_app:girdra_password@127.0.0.1:27018/girdra_dev?authSource=girdra_dev&replicaSet=rs0" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadFromEscapesMongoCredentials(t *testing.T) {
	path := writeDotenv(
		t,
		"MONGO_HOST=db.internal\nMONGO_PORT=27018\nMONGO_DATABASE=girdra_dev\nMONGO_APP_USERNAME=user@name\nMONGO_APP_PASSWORD=p:/?#\n",
	)

	cfg, err := LoadFrom(path, lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	want := "mongodb://user%40name:p%3A%2F%3F%23@db.internal:27018/girdra_dev?authSource=girdra_dev&replicaSet=rs0"
	if cfg.MongoURI != want {
		t.Fatalf("MongoURI=%q want %q", cfg.MongoURI, want)
	}
}

func TestLoadFromReadsMongoPasswordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	values := map[string]string{
		"MONGO_HOST":              "mongo",
		"MONGO_APP_USERNAME":      "girdra",
		"MONGO_APP_PASSWORD":      "ignored",
		"MONGO_APP_PASSWORD_FILE": path,
	}
	dotenv := filepath.Join(t.TempDir(), "missing")

	if _, err := LoadFrom(dotenv, lookup(values)); err == nil {
		t.Fatal("a missing password file was accepted")
	}

	//nolint:gosec // G101: fixture credentials.
	for content, want := range map[string]string{
		"from-file\n": "mongodb://girdra:from-file@mongo:27017/girdra?authSource=girdra&replicaSet=rs0",
		"\n":          "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		cfg, err := LoadFrom(dotenv, lookup(values))
		if (err != nil) != (want == "") || cfg.MongoURI != want {
			t.Fatalf("password file %q: URI %q, error %v", content, cfg.MongoURI, err)
		}
	}
}

func TestLoadFromExplicitMongoURIWins(t *testing.T) {
	path := writeDotenv(
		t,
		"MONGO_URI=mongodb://explicit.example/custom\nMONGO_HOST=ignored\nMONGO_PORT=27099\nMONGO_DATABASE=girdra_dev\nMONGO_APP_USERNAME=ignored\nMONGO_APP_PASSWORD=ignored\n",
	)

	cfg, err := LoadFrom(path, lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.MongoURI != "mongodb://explicit.example/custom" ||
		cfg.MongoDatabase != "girdra_dev" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadFromEnvironmentWinsPerMongoField(t *testing.T) {
	path := writeDotenv(
		t,
		"APP_PORT=9000\nMONGO_HOST=dotenv-host\nMONGO_PORT=27018\nMONGO_DATABASE=dotenv_db\nMONGO_APP_USERNAME=dotenv_user\nMONGO_APP_PASSWORD=dotenv_password\n",
	)
	environment := map[string]string{
		"APP_PORT":           "7000",
		"MONGO_HOST":         "environment-host",
		"MONGO_DATABASE":     "environment_db",
		"MONGO_APP_PASSWORD": "environment_password",
	}

	cfg, err := LoadFrom(path, lookup(environment))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G101: fixture credentials expected from the test dotenv file.
	want := "mongodb://dotenv_user:environment_password@environment-host:27018/environment_db?authSource=environment_db&replicaSet=rs0"
	if cfg.Port != "7000" || cfg.MongoURI != want ||
		cfg.MongoDatabase != "environment_db" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadFromEnvironmentExplicitURIWins(t *testing.T) {
	path := writeDotenv(
		t,
		"MONGO_URI=mongodb://dotenv/girdra\nMONGO_HOST=dotenv-host\n",
	)

	cfg, err := LoadFrom(
		path,
		lookup(map[string]string{"MONGO_URI": "mongodb://environment/girdra"}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.MongoURI != "mongodb://environment/girdra" {
		t.Fatalf("unexpected URI: %q", cfg.MongoURI)
	}
}

func TestLoadFromSchemaValidationDefaultsToDisabled(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.MongoApplySchemas {
		t.Fatal(
			"Mongo schema application should be disabled by default for readWrite application users",
		)
	}
}

func TestLoadFromParsesMongoSchemaValidationFlag(t *testing.T) {
	path := writeDotenv(t, "MONGO_APPLY_SCHEMAS=true\n")

	cfg, err := LoadFrom(path, lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.MongoApplySchemas {
		t.Fatal("Mongo schema application flag was not parsed")
	}
}

func TestLoadFromUsesDefaultsWithoutDotenv(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Environment != "development" || cfg.Port != "8080" ||
		cfg.MongoDatabase != "girdra" ||
		cfg.MongoURI != "mongodb://localhost:27017/girdra" ||
		cfg.FilesDir != "data/files" ||
		cfg.SettingsKeyFile != "data/keys/settings.key" ||
		cfg.Version != "dev" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadFromReadsBuildVersion(t *testing.T) {
	cfg, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"APP_VERSION": " 1a2b3c4 "}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Version != "1a2b3c4" {
		t.Fatalf("version = %q, want 1a2b3c4", cfg.Version)
	}

	blank, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"APP_VERSION": "  "}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if blank.Version != "dev" {
		t.Fatalf("blank version = %q, want dev", blank.Version)
	}
}

func TestLoadFromReadsFilesDirectory(t *testing.T) {
	for value, want := range map[string]string{" /srv/files ": "/srv/files", " ": "data/files"} {
		cfg, err := LoadFrom(
			filepath.Join(t.TempDir(), "missing"),
			lookup(map[string]string{"GIRDRA_FILES_DIR": value}),
		)
		if err != nil {
			t.Fatal(err)
		}

		if cfg.FilesDir != want {
			t.Fatalf("files directory for %q = %q, want %q", value, cfg.FilesDir, want)
		}
	}
}

func TestLoadFromRejectsUnknownEnvironment(t *testing.T) {
	_, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"APP_ENV": "staging"}),
	)
	if err == nil {
		t.Fatal("expected APP_ENV error")
	}
}

func TestLoadFromDoesNotExecuteDotenv(t *testing.T) {
	path := writeDotenv(t, "APP_PORT=$(touch /tmp/girdra-dotenv-must-not-run)\n")

	cfg, err := LoadFrom(path, lookup(nil))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Port != "$(touch /tmp/girdra-dotenv-must-not-run)" {
		t.Fatalf("dotenv value was transformed: %q", cfg.Port)
	}
}

func TestLoadFromAllowsInsecureHTTPOnlyWhenAsked(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		cfg, err := LoadFrom(missing, lookup(map[string]string{"ALLOW_INSECURE_HTTP": value}))
		if err != nil || cfg.AllowInsecureHTTP != want {
			t.Fatalf("%q: AllowInsecureHTTP = %t, %v, want %t", value, cfg.AllowInsecureHTTP, err, want)
		}
	}

	if cfg, err := LoadFrom(missing, lookup(nil)); err != nil || cfg.AllowInsecureHTTP {
		t.Fatalf("default: AllowInsecureHTTP = %t, %v", cfg.AllowInsecureHTTP, err)
	}

	if _, err := LoadFrom(missing, lookup(map[string]string{"ALLOW_INSECURE_HTTP": "yes"})); err == nil {
		t.Fatal("expected ALLOW_INSECURE_HTTP error")
	}
}

func TestLoadFromMetricsSettings(t *testing.T) {
	load := func(values map[string]string) (Config, error) {
		return LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(values))
	}

	for name, values := range map[string]map[string]string{
		"default":               {},
		"blank":                 {"METRICS_ENABLED": " "},
		"unused port unchecked": {"METRICS_ENABLED": "false", "METRICS_PORT": "none"},
	} {
		if cfg, err := load(values); err != nil || cfg.MetricsEnabled {
			t.Errorf("%s: enabled = %t, error = %v", name, cfg.MetricsEnabled, err)
		}
	}

	if cfg, err := load(map[string]string{"METRICS_ENABLED": "true"}); err != nil ||
		!cfg.MetricsEnabled || cfg.MetricsPort != "9090" {
		t.Errorf("enabled: %+v, error = %v", cfg, err)
	}

	for want, values := range map[string]map[string]string{
		"METRICS_ENABLED must be":        {"METRICS_ENABLED": "maybe"},
		"METRICS_PORT must be":           {"METRICS_ENABLED": "true", "METRICS_PORT": "70000"},
		"METRICS_PORT must differ":       {"METRICS_ENABLED": "true", "METRICS_PORT": "8080"},
		"must differ from APP_PORT (90)": {"METRICS_ENABLED": "true", "METRICS_PORT": "90", "APP_PORT": "90"},
	} {
		if _, err := load(values); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
}

func TestLoadFromReadsImportURLHosts(t *testing.T) {
	cfg, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"IMPORT_URL_HOSTS": " House.Example , ,other.example"}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(cfg.ImportURLHosts, "|"); got != "house.example|other.example" {
		t.Fatalf("hosts = %q", got)
	}

	none, err := LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(nil))
	if err != nil || len(none.ImportURLHosts) != 0 {
		t.Fatalf("default hosts = %v, %v", none.ImportURLHosts, err)
	}
}

func TestLoadFromReadsUpdateSettings(t *testing.T) {
	off, err := LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(nil))
	if err != nil || off.UpdatesEnabled || off.UpdatesAgentToken != "" {
		t.Fatalf("defaults = %+v, %v", off, err)
	}

	on, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"UPDATES_ENABLED": "true", "UPDATES_AGENT_TOKEN": " secret "}),
	)
	if err != nil || !on.UpdatesEnabled || on.UpdatesAgentToken != "secret" {
		t.Fatalf("enabled = %+v, %v", on, err)
	}

	portal, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"PORTAL_GITHUB_CLIENT_ID": " id ", "PORTAL_GITHUB_CLIENT_SECRET": " s "}),
	)
	if err != nil || portal.PortalGitHubClientID != "id" || portal.PortalGitHubClientSecret != "s" {
		t.Fatalf("portal sign-in = %+v, %v", portal, err)
	}

	turnstile, err := LoadFrom(
		filepath.Join(t.TempDir(), "missing"),
		lookup(map[string]string{"PORTAL_TURNSTILE_SITE_KEY": " site ", "PORTAL_TURNSTILE_SECRET_KEY": " key "}),
	)
	if err != nil || turnstile.PortalTurnstileSiteKey != "site" || turnstile.PortalTurnstileSecretKey != "key" {
		t.Fatalf("turnstile = %+v, %v", turnstile, err)
	}

	_, err = LoadFrom(filepath.Join(t.TempDir(), "missing"), lookup(map[string]string{"UPDATES_ENABLED": "maybe"}))
	if err == nil || !strings.Contains(err.Error(), "UPDATES_ENABLED must be") {
		t.Fatalf("invalid flag error = %v", err)
	}
}
