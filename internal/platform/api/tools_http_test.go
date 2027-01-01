package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
)

type toolWorkspaceFake struct {
	owner, workspace string
	reject           bool
}

func (f *toolWorkspaceFake) GetSpace(_ context.Context, owner, workspace string) (productivity.Space, error) {
	f.owner, f.workspace = owner, workspace
	if f.reject {
		return productivity.Space{}, domain.ErrNotFound
	}

	return productivity.Space{ID: workspace, OwnerID: owner}, nil
}

func TestToolInvocationUsesAuthenticatedOwnerAndReplaysContract(t *testing.T) {
	var received workflow.ToolRequest

	workspaces := &toolWorkspaceFake{}

	registry, err := tools.New(tools.Definition{
		Contract: tools.Contract{
			Name: "test.write", Scope: "girdra.write",
			Input: map[string]any{"type": "object"}, Output: map[string]any{"type": "object"},
		},
		Execute: func(_ context.Context, request workflow.ToolRequest) (any, error) {
			received = request

			return map[string]any{"accepted": true}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	server := testRouterWithPurchases(t, &memoryPurchases{},
		func(h *Handler) { ConfigureTools(h, registry, workspaces) })
	defer server.Close()

	spoofed, err := http.Post(server.URL+"/api/v1/tools", "application/json", strings.NewReader(
		`{"name":"test.write","ownerId":"forged-owner","workspaceId":"space-a","idempotencyKey":"key-a","parameters":{"version":3}}`,
	))
	if err != nil {
		t.Fatal(err)
	}

	_ = spoofed.Body.Close()
	if spoofed.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("client-supplied ownerId must be refused, status = %d", spoofed.StatusCode)
	}

	response, err := http.Post(server.URL+"/api/v1/tools", "application/json", strings.NewReader(
		`{"name":"test.write","workspaceId":"space-a","idempotencyKey":"key-a","parameters":{"version":3}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		var problem map[string]any

		_ = json.NewDecoder(response.Body).Decode(&problem)
		t.Fatalf("status = %d, problem = %#v", response.StatusCode, problem)
	}

	if received.OwnerID != "development@local" || received.WorkspaceID != "space-a" ||
		received.IdempotencyKey != "key-a" || received.Parameters["version"] != float64(3) {
		t.Fatalf("contexte outil inattendu: %+v", received)
	}

	if workspaces.owner != received.OwnerID || workspaces.workspace != received.WorkspaceID {
		t.Fatalf("workspace was not verified for the authenticated owner: %+v", workspaces)
	}

	var output map[string]any
	if err := json.NewDecoder(response.Body).Decode(&output); err != nil {
		t.Fatal(err)
	}

	if output["accepted"] != true {
		t.Fatalf("unexpected tool result: %#v", output)
	}

	workspaces.reject = true

	rejected, err := http.Post(server.URL+"/api/v1/tools", "application/json", strings.NewReader(
		`{"name":"test.write","workspaceId":"foreign-space","idempotencyKey":"key-b","parameters":{}}`,
	))
	if err != nil {
		t.Fatal(err)
	}

	_ = rejected.Body.Close()
	if rejected.StatusCode != http.StatusNotFound {
		t.Fatalf("inaccessible workspace was accepted, status = %d", rejected.StatusCode)
	}
}
