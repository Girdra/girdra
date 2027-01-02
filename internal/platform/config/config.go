package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	uberconfig "go.uber.org/config"
)

// Default paths are relative to the working directory; the image sets absolute ones.
const (
	defaultFilesDir        = "data/files"
	defaultSettingsKeyFile = "data/keys/settings.key"
)

type Config struct {
	Environment string
	Port        string
	// SettingsKeyFile holds the key that encrypts the stored settings. It is
	// created at the first start.
	SettingsKeyFile string
	// FilesDir holds the attachments stored on disk.
	FilesDir          string
	MongoURI          string
	MongoDatabase     string
	MongoApplySchemas bool
	// AllowInsecureHTTP lets production sessions work over plain HTTP on a trusted network.
	AllowInsecureHTTP bool
	// Version is the version and the commit of the image, such as 1.2.3+1a2b3c4d5e6f (APP_VERSION).
	Version string
	// MetricsEnabled serves the Prometheus metrics on MetricsPort, never on Port.
	MetricsEnabled bool
	MetricsPort    string
	// ImportURLHosts are the host names girdra_import_list may download a bundle from. Empty disables it.
	ImportURLHosts []string
	// UpdatesEnabled turns on the release check and the deployment requests from the app (UPDATES_ENABLED).
	UpdatesEnabled bool
	// UpdatesAgentToken is the secret of the host agent that carries the requests out (UPDATES_AGENT_TOKEN).
	UpdatesAgentToken string
	// PortalGitHubClientID and PortalGitHubClientSecret are the OAuth app that signs portal visitors in
	// (PORTAL_GITHUB_CLIENT_ID, PORTAL_GITHUB_CLIENT_SECRET). Without both, the portal has no sign-in.
	PortalGitHubClientID     string
	PortalGitHubClientSecret string
	// PortalTurnstileSiteKey and PortalTurnstileSecretKey turn on a Cloudflare Turnstile challenge on the
	// request form of the portal (PORTAL_TURNSTILE_SITE_KEY, PORTAL_TURNSTILE_SECRET_KEY). Both are needed.
	PortalTurnstileSiteKey   string
	PortalTurnstileSecretKey string
}

type bootstrapConfig struct {
	Environment      string `yaml:"APP_ENV"`
	Port             string `yaml:"APP_PORT"`
	SettingsKeyFile  string `yaml:"GIRDRA_SETTINGS_KEY_FILE"`
	FilesDir         string `yaml:"GIRDRA_FILES_DIR"`
	MongoURI         string `yaml:"MONGO_URI"`
	MongoHost        string `yaml:"MONGO_HOST"`
	MongoPort        string `yaml:"MONGO_PORT"`
	MongoDatabase    string `yaml:"MONGO_DATABASE"`
	MongoAppUsername string `yaml:"MONGO_APP_USERNAME"`
	MongoAppPassword string `yaml:"MONGO_APP_PASSWORD"`
	// MongoAppPasswordFile holds the password instead, so that it stays out of the environment.
	MongoAppPasswordFile string `yaml:"MONGO_APP_PASSWORD_FILE"`
	MongoApplySchemas    string `yaml:"MONGO_APPLY_SCHEMAS"`
	AllowInsecureHTTP    string `yaml:"ALLOW_INSECURE_HTTP"`
	Version              string `yaml:"APP_VERSION"`
	MetricsEnabled       string `yaml:"METRICS_ENABLED"`
	MetricsPort          string `yaml:"METRICS_PORT"`
	ImportURLHosts       string `yaml:"IMPORT_URL_HOSTS"`
	UpdatesEnabled       string `yaml:"UPDATES_ENABLED"`
	UpdatesAgentToken    string `yaml:"UPDATES_AGENT_TOKEN"`

	PortalGitHubClientID     string `yaml:"PORTAL_GITHUB_CLIENT_ID"`
	PortalGitHubClientSecret string `yaml:"PORTAL_GITHUB_CLIENT_SECRET"`

	PortalTurnstileSiteKey   string `yaml:"PORTAL_TURNSTILE_SITE_KEY"`
	PortalTurnstileSecretKey string `yaml:"PORTAL_TURNSTILE_SECRET_KEY"`
}

var bootstrapKeys = []string{
	"APP_ENV",
	"APP_PORT",
	"MONGO_URI",
	"GIRDRA_SETTINGS_KEY_FILE",
	"GIRDRA_FILES_DIR",
	"MONGO_HOST",
	"MONGO_PORT",
	"MONGO_DATABASE",
	"MONGO_APP_USERNAME",
	"MONGO_APP_PASSWORD",
	"MONGO_APP_PASSWORD_FILE",
	"MONGO_APPLY_SCHEMAS",
	"ALLOW_INSECURE_HTTP",
	"APP_VERSION",
	"METRICS_ENABLED",
	"METRICS_PORT",
	"IMPORT_URL_HOSTS",
	"UPDATES_ENABLED",
	"UPDATES_AGENT_TOKEN",
	"PORTAL_GITHUB_CLIENT_ID",
	"PORTAL_GITHUB_CLIENT_SECRET",
	"PORTAL_TURNSTILE_SITE_KEY",
	"PORTAL_TURNSTILE_SECRET_KEY",
}

func Load() (Config, error) {
	return LoadFrom(".env", os.LookupEnv)
}

func LoadFrom(
	dotenvPath string,
	lookup func(string) (string, bool),
) (Config, error) {
	defaults := map[string]string{
		"APP_ENV":             "development",
		"APP_PORT":            "8080",
		"MONGO_APPLY_SCHEMAS": "false",
		"MONGO_HOST":          "localhost",
		"MONGO_PORT":          "27017",
		"MONGO_DATABASE":      "girdra",
		"GIRDRA_FILES_DIR":    defaultFilesDir,
		"APP_VERSION":         "dev",
		"METRICS_PORT":        "9090",
	}

	dotenv, err := readDotenv(dotenvPath)
	if err != nil {
		return Config{}, err
	}

	environment := make(map[string]string, len(bootstrapKeys))
	for _, key := range bootstrapKeys {
		if value, ok := lookup(key); ok {
			environment[key] = value
		}
	}

	layers := make([][]byte, 0, 3)

	for _, values := range []map[string]string{defaults, dotenv, environment} {
		raw, marshalErr := json.Marshal(values)
		if marshalErr != nil {
			return Config{}, fmt.Errorf(
				"encode bootstrap config: %w",
				marshalErr,
			)
		}

		layers = append(layers, raw)
	}

	// The options are appended one by one: the size of the slice is not computed from the number of layers.
	var yamlOptions []uberconfig.YAMLOption

	yamlOptions = append(
		yamlOptions,
		uberconfig.Permissive(),
		uberconfig.Expand(nil),
	)
	for _, layer := range layers {
		yamlOptions = append(
			yamlOptions,
			uberconfig.Source(strings.NewReader(string(layer))),
		)
	}

	provider, err := uberconfig.NewYAML(yamlOptions...)
	if err != nil {
		return Config{}, fmt.Errorf("build bootstrap config: %w", err)
	}

	var raw bootstrapConfig
	if err = provider.Get("").Populate(&raw); err != nil {
		return Config{}, fmt.Errorf("decode bootstrap config: %w", err)
	}

	raw.Environment = strings.TrimSpace(raw.Environment)
	raw.Port = strings.TrimSpace(raw.Port)
	raw.MongoURI = strings.TrimSpace(raw.MongoURI)
	raw.MongoHost = strings.TrimSpace(raw.MongoHost)
	raw.MongoPort = strings.TrimSpace(raw.MongoPort)
	raw.MongoDatabase = strings.TrimSpace(raw.MongoDatabase)
	raw.MongoAppUsername = strings.TrimSpace(raw.MongoAppUsername)
	raw.MongoApplySchemas = strings.TrimSpace(raw.MongoApplySchemas)
	raw.Version = strings.TrimSpace(raw.Version)

	if raw.Version == "" {
		raw.Version = "dev"
	}

	raw.FilesDir = strings.TrimSpace(raw.FilesDir)
	if raw.FilesDir == "" {
		raw.FilesDir = defaultFilesDir
	}

	raw.SettingsKeyFile = strings.TrimSpace(raw.SettingsKeyFile)
	if raw.SettingsKeyFile == "" {
		raw.SettingsKeyFile = defaultSettingsKeyFile
	}

	mongoURI := raw.MongoURI
	if mongoURI == "" {
		raw.MongoAppPassword, err = mongoPassword(raw)
		if err != nil {
			return Config{}, err
		}

		mongoURI = buildMongoURI(raw)
	}

	applySchemas := false

	if raw.MongoApplySchemas != "" {
		var parseErr error

		applySchemas, parseErr = strconv.ParseBool(raw.MongoApplySchemas)
		if parseErr != nil {
			return Config{}, fmt.Errorf(
				"MONGO_APPLY_SCHEMAS must be true or false",
			)
		}
	}

	allowInsecureHTTP := false

	switch strings.TrimSpace(raw.AllowInsecureHTTP) {
	case "", "false":
	case "true":
		allowInsecureHTTP = true
	default:
		return Config{}, fmt.Errorf(
			"ALLOW_INSECURE_HTTP must be true or false",
		)
	}

	metricsEnabled, metricsPort, err := metricsSettings(raw)
	if err != nil {
		return Config{}, err
	}

	updatesEnabled := false

	if value := strings.TrimSpace(raw.UpdatesEnabled); value != "" {
		parsed, parseErr := strconv.ParseBool(value)
		if parseErr != nil {
			return Config{}, fmt.Errorf("UPDATES_ENABLED must be true or false")
		}

		updatesEnabled = parsed
	}

	cfg := Config{
		Environment:       raw.Environment,
		Port:              raw.Port,
		MongoURI:          mongoURI,
		SettingsKeyFile:   raw.SettingsKeyFile,
		FilesDir:          raw.FilesDir,
		MongoDatabase:     raw.MongoDatabase,
		MongoApplySchemas: applySchemas,
		AllowInsecureHTTP: allowInsecureHTTP,
		Version:           raw.Version,
		MetricsEnabled:    metricsEnabled,
		MetricsPort:       metricsPort,
		ImportURLHosts:    splitHosts(raw.ImportURLHosts),
		UpdatesEnabled:    updatesEnabled,
		UpdatesAgentToken: strings.TrimSpace(raw.UpdatesAgentToken),

		PortalGitHubClientID:     strings.TrimSpace(raw.PortalGitHubClientID),
		PortalGitHubClientSecret: strings.TrimSpace(raw.PortalGitHubClientSecret),
		PortalTurnstileSiteKey:   strings.TrimSpace(raw.PortalTurnstileSiteKey),
		PortalTurnstileSecretKey: strings.TrimSpace(raw.PortalTurnstileSecretKey),
	}
	switch cfg.Environment {
	case "development", "test", "production":
	default:
		return Config{}, fmt.Errorf(
			"APP_ENV must be one of development, test, production",
		)
	}

	return cfg, nil
}

// metricsSettings checks the port only when metrics are enabled: a leftover
// value must not prevent the start.
func metricsSettings(raw bootstrapConfig) (bool, string, error) {
	port := strings.TrimSpace(raw.MetricsPort)

	value := strings.TrimSpace(raw.MetricsEnabled)
	if value == "" {
		return false, port, nil
	}

	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, "", fmt.Errorf("METRICS_ENABLED must be true or false")
	}

	if !enabled {
		return false, port, nil
	}

	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return false, "", fmt.Errorf("METRICS_PORT must be a port number between 1 and 65535")
	}

	if port == raw.Port {
		return false, "", fmt.Errorf("METRICS_PORT must differ from APP_PORT (%s)", raw.Port)
	}

	return true, port, nil
}

// mongoPassword prefers MONGO_APP_PASSWORD_FILE.
func mongoPassword(raw bootstrapConfig) (string, error) {
	path := strings.TrimSpace(raw.MongoAppPasswordFile)
	if path == "" {
		return raw.MongoAppPassword, nil
	}

	content, err := os.ReadFile(path) // #nosec G304 G703 -- path is supplied by the deployment operator.
	if err != nil {
		return "", fmt.Errorf("read MONGO_APP_PASSWORD_FILE: %w", err)
	}

	password := strings.TrimSpace(string(content))
	if password == "" {
		return "", fmt.Errorf("MONGO_APP_PASSWORD_FILE %q is empty", path)
	}

	return password, nil
}

func buildMongoURI(cfg bootstrapConfig) string {
	uri := url.URL{
		Scheme: "mongodb",
		Host:   net.JoinHostPort(cfg.MongoHost, cfg.MongoPort),
		Path:   "/" + cfg.MongoDatabase,
	}
	if cfg.MongoAppUsername != "" || cfg.MongoAppPassword != "" {
		uri.User = url.UserPassword(cfg.MongoAppUsername, cfg.MongoAppPassword)
		query := url.Values{}
		query.Set("authSource", cfg.MongoDatabase)
		query.Set("replicaSet", "rs0")
		uri.RawQuery = query.Encode()
	}

	return uri.String()
}

func readDotenv(path string) (map[string]string, error) {
	values := make(map[string]string)

	file, err := os.Open(filepath.Clean(path))
	if os.IsNotExist(err) {
		return values, nil
	}

	if err != nil {
		return nil, fmt.Errorf("open dotenv %s: %w", path, err)
	}

	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)

	lineNumber := 0
	for scanner.Scan() {
		lineNumber++

		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		key, value, ok := strings.Cut(line, "=")

		key = strings.TrimSpace(key)
		if !ok || !validKey(key) {
			return nil, fmt.Errorf(
				"invalid dotenv syntax at %s:%d",
				path,
				lineNumber,
			)
		}

		if !contains(bootstrapKeys, key) {
			continue
		}

		value = strings.TrimSpace(value)
		if len(value) >= 2 &&
			((value[0] == '\'' && value[len(value)-1] == '\'') || (value[0] == '"' && value[len(value)-1] == '"')) {
			value = value[1 : len(value)-1]
		}

		values[key] = value
	}

	if err = scanner.Err(); err != nil {
		return nil, fmt.Errorf("read dotenv %s: %w", path, err)
	}

	return values, nil
}

func validKey(key string) bool {
	if key == "" || ((key[0] < 'A' || key[0] > 'Z') && key[0] != '_') {
		return false
	}

	for i := 1; i < len(key); i++ {
		if (key[i] < 'A' || key[i] > 'Z') && (key[i] < '0' || key[i] > '9') &&
			key[i] != '_' {
			return false
		}
	}

	return true
}

func contains(values []string, target string) bool {
	return slices.Contains(values, target)
}

func (c Config) Production() bool { return c.Environment == "production" }

func splitHosts(value string) []string {
	var hosts []string

	for _, host := range strings.Split(value, ",") {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			hosts = append(hosts, host)
		}
	}

	return hosts
}
