package mongo

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"go.girdra.dev/girdra/internal/platform/config"
)

const mongoIntegrationURIKey = "GIRDRA_MONGO_INTEGRATION_URI"

func mongoIntegrationURI(t *testing.T) string {
	t.Helper()

	if uri := strings.TrimSpace(os.Getenv(mongoIntegrationURIKey)); uri != "" {
		return uri
	}

	dotenvPath, found, err := findProjectDotenv()
	if err != nil {
		t.Fatalf("locate project .env for MongoDB integration tests: %v", err)
	}

	if !found {
		t.Skip(
			".env is absent and GIRDRA_MONGO_INTEGRATION_URI is not set; Mongo integration is explicitly unavailable",
		)
	}

	uri, found, err := readDotenvValue(dotenvPath, mongoIntegrationURIKey)
	if err != nil {
		t.Fatalf("read GIRDRA_MONGO_INTEGRATION_URI from project .env: %v", err)
	}

	if found && strings.TrimSpace(uri) != "" {
		return strings.TrimSpace(uri)
	}

	cfg, err := config.LoadFrom(dotenvPath, os.LookupEnv)
	if err != nil {
		t.Fatalf("load MongoDB integration server from project .env: %v", err)
	}

	return cfg.MongoURI
}

func mongoIntegrationDatabaseName(prefix string) string {
	return prefix + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
}

func findProjectDotenv() (string, bool, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", false, err
	}

	for {
		dotenvPath := filepath.Join(directory, ".env")
		if _, err := os.Stat(dotenvPath); err == nil {
			return dotenvPath, true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}

		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return "", false, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return "", false, nil
		}

		directory = parent
	}
}

func readDotenvValue(path, key string) (string, bool, error) {
	//nolint:gosec // G304: the path is the repository dotenv file located by the test helper.
	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))

		name, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(name) != key {
			continue
		}

		value, err = parseDotenvValue(strings.TrimSpace(value))
		if err != nil {
			return "", false, fmt.Errorf("parse %s: %w", key, err)
		}

		return value, true, nil
	}

	if err := scanner.Err(); err != nil {
		return "", false, err
	}

	return "", false, nil
}

func parseDotenvValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}

	if value[0] == '\'' || value[0] == '"' {
		quote := value[0]
		if len(value) < 2 || value[len(value)-1] != quote {
			return "", errors.New("unterminated quoted value")
		}

		return value[1 : len(value)-1], nil
	}

	if comment := strings.Index(value, " #"); comment >= 0 {
		value = value[:comment]
	}

	return strings.TrimSpace(value), nil
}
