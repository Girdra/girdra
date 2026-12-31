package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

const healthURL = "http://127.0.0.1:8080/health"

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Version string `json:"version"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	client := &http.Client{Timeout: 2 * time.Second}

	return check(ctx, client, healthURL, os.Getenv("APP_VERSION"))
}

func check(ctx context.Context, client *http.Client, url, expectedVersion string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create healthcheck request: %w", err)
	}

	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("request API health: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("API health returned HTTP %d", response.StatusCode)
	}

	var body healthResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return fmt.Errorf("decode API health response: %w", err)
	}

	if body.Status != "ok" || body.Service != "girdra-api" {
		return fmt.Errorf("API health is not ready: status=%q service=%q", body.Status, body.Service)
	}

	if expectedVersion == "" || body.Version != expectedVersion {
		return fmt.Errorf("API health version %q does not match image version %q", body.Version, expectedVersion)
	}

	return nil
}
