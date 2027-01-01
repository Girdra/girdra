package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/mcpauth"
)

func callMCPTool(
	t *testing.T,
	service *Services,
	token mcpauth.Token,
	name, arguments string,
) string {
	t.Helper()

	if mcpauth.HasScope(token, mcpauth.ScopeWrite) && token.Subject == "" {
		token.Subject = "test-owner"
		token.ClientID = "test-client"
	}

	call := func(body, session string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(
			http.MethodPost,
			"http://girdra.example/mcp",
			strings.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")

		if session != "" {
			request.Header.Set("Mcp-Session-Id", session)
		}

		response := httptest.NewRecorder()
		service.Handler().ServeHTTP(response, WithToken(request, token))

		return response
	}

	initialized := call(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		"",
	)
	if initialized.Code != http.StatusOK {
		t.Fatalf("initialize %d: %s", initialized.Code, initialized.Body.String())
	}

	body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":` +
		quotedJSON(t, name) + `,"arguments":` + arguments + `}}`

	response := call(body, initialized.Header().Get("Mcp-Session-Id"))
	if response.Code != http.StatusOK {
		t.Fatalf("call %d: %s", response.Code, response.Body.String())
	}

	return response.Body.String()
}

func quotedJSON(t *testing.T, value string) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}
