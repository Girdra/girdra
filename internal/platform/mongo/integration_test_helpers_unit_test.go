package mongo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadDotenvValueSupportsQuotedExportAndComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")

	content := "# configuration locale\nexport OTHER=value\nexport GIRDRA_MONGO_INTEGRATION_URI=\"mongodb://localhost:27017/?replicaSet=rs0\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	got, found, err := readDotenvValue(path, mongoIntegrationURIKey)
	if err != nil {
		t.Fatal(err)
	}

	if !found || got != "mongodb://localhost:27017/?replicaSet=rs0" {
		t.Fatalf("dotenv value = %q, found=%v", got, found)
	}
}

func TestReadDotenvValueReturnsAbsentKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("MONGO_URI=mongodb://localhost:27017/girdra\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, found, err := readDotenvValue(path, mongoIntegrationURIKey)
	if err != nil {
		t.Fatal(err)
	}

	if found || got != "" {
		t.Fatalf("dotenv value = %q, found=%v, want absent", got, found)
	}
}

func TestParseDotenvValueRejectsUnterminatedQuote(t *testing.T) {
	if _, err := parseDotenvValue("\"mongodb://localhost"); err == nil {
		t.Fatal("expected unterminated quote error")
	}
}
