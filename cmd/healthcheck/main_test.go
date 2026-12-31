package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name            string
		statusCode      int
		body            string
		expectedVersion string
		wantErr         bool
	}{
		{
			name:            "healthy expected version",
			statusCode:      http.StatusOK,
			body:            `{"status":"ok","service":"girdra-api","version":"abc1234"}`,
			expectedVersion: "abc1234",
		},
		{
			name:            "wrong version",
			statusCode:      http.StatusOK,
			body:            `{"status":"ok","service":"girdra-api","version":"old0000"}`,
			expectedVersion: "abc1234",
			wantErr:         true,
		},
		{
			name:            "unhealthy response",
			statusCode:      http.StatusServiceUnavailable,
			body:            `{"status":"unavailable","service":"girdra-api","version":"abc1234"}`,
			expectedVersion: "abc1234",
			wantErr:         true,
		},
		{
			name:            "malformed response",
			statusCode:      http.StatusOK,
			body:            `{`,
			expectedVersion: "abc1234",
			wantErr:         true,
		},
		{
			name:       "missing expected version",
			statusCode: http.StatusOK,
			body:       `{"status":"ok","service":"girdra-api","version":"abc1234"}`,
			wantErr:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.statusCode)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			err := check(ctx, server.Client(), server.URL, test.expectedVersion)
			if (err != nil) != test.wantErr {
				t.Fatalf("check() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
