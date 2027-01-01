package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
)

// Keep the published operation IDs and methods stable when moving registration
// between adapter files. A failure prints the complete contract to review.
func TestOpenAPIRouteRegistrationContract(t *testing.T) {
	server := testRouter(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var document struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatal(err)
	}

	var operations []string

	for path, methods := range document.Paths {
		for method, operation := range methods {
			if operation.OperationID != "" {
				operations = append(operations, fmt.Sprintf("%s %s %s", method, path, operation.OperationID))
			}
		}
	}

	sort.Strings(operations)

	contract := strings.Join(operations, "\n")

	const wantSHA256 = "011abf9d9da1c330bdbc4d308b0bdaa53c2be29358b1cb41189395221fe7af18"
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(contract))); got != wantSHA256 {
		t.Fatalf("OpenAPI registration changed (%d operations, SHA-256 %s):\n%s", len(operations), got, contract)
	}
}
