package listtransfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

func allowAll(string, string, syscall.RawConn) error { return nil }

func TestFetchDownloadsAndDecodesTheBundle(t *testing.T) {
	data, err := os.ReadFile("testdata/house-v1.json")
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()

	fetcher := newFetcher([]string{"127.0.0.1"}, allowAll)
	fetcher.client.Transport = server.Client().Transport

	sum := sha256.Sum256(data)

	bundle, err := fetcher.Fetch(context.Background(), server.URL+"/mcp/exports/token", hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	if bundle.Format != Format || len(bundle.Items) == 0 {
		t.Fatalf("bundle = %+v", bundle)
	}

	_, err = fetcher.Fetch(context.Background(), server.URL, strings.Repeat("0", 64))
	if !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("wrong digest error = %v", err)
	}
}

func TestFetchRefusesUnsafeAddresses(t *testing.T) {
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://other.example/", http.StatusFound)
	}))
	defer redirect.Close()

	fetcher := newFetcher([]string{"127.0.0.1", "house.example"}, allowAll)
	fetcher.client.Transport = redirect.Client().Transport

	for name, address := range map[string]string{
		"plain http":   "http://house.example/x",
		"other host":   "https://evil.example/x",
		"userinfo":     "https://user@house.example/x",
		"not a url":    "::",
		"no host":      "https:///x",
		"redirect":     redirect.URL + "/x",
		"empty string": "",
	} {
		if _, err := fetcher.Fetch(context.Background(), address, ""); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}

	if _, err := NewFetcher(nil).Fetch(context.Background(), "https://house.example/x", ""); err == nil ||
		!strings.Contains(err.Error(), "IMPORT_URL_HOSTS") {
		t.Fatalf("disabled fetcher error = %v", err)
	}
}

func TestPublicOnlyRejectsPrivateAddresses(t *testing.T) {
	for _, address := range []string{"127.0.0.1:443", "10.0.0.5:443", "192.168.1.2:443", "169.254.169.254:80", "[::1]:443", "[fd00::1]:443"} {
		if publicOnly("tcp", address, nil) == nil {
			t.Errorf("%s accepted", address)
		}
	}

	if err := publicOnly("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("public address rejected: %v", err)
	}
}

func TestFetchErrorDoesNotLeakTheToken(t *testing.T) {
	fetcher := newFetcher([]string{"127.0.0.1"}, allowAll)

	_, err := fetcher.Fetch(context.Background(), "https://127.0.0.1:1/mcp/exports/secret-token", "")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error = %v", err)
	}
}
