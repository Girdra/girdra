package mongo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsKeyFileIsNeverOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.key")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := writeSettingsKey(path); err != nil {
		t.Fatal(err)
	}

	// An empty file is a broken key, not a missing one.
	if _, err := readSettingsKey(path); err == nil || os.IsNotExist(err) {
		t.Fatalf("empty key file: %v", err)
	}
}
