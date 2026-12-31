package tools

import (
	"context"
	"testing"

	"girdra.dev/girdra/internal/ownerscope"
	"girdra.dev/girdra/internal/workflow"
)

func TestCatalogIsSortedAndPublishesContracts(t *testing.T) {
	run := func(context.Context, workflow.ToolRequest) (any, error) { return map[string]any{"ok": true}, nil }

	registry, err := New(
		Definition{
			Contract: Contract{
				Name:   "z.write",
				Scope:  "girdra.write",
				Input:  map[string]any{"type": "object"},
				Output: map[string]any{"type": "object"},
			},
			Execute: run,
		},
		Definition{
			Contract: Contract{
				Name:   "a.read",
				Scope:  "girdra.read",
				Input:  map[string]any{"type": "object"},
				Output: map[string]any{"type": "string"},
			},
			Execute: run,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	catalog := registry.Catalog()
	if len(catalog) != 2 || catalog[0].Name != "a.read" || catalog[1].Name != "z.write" {
		t.Fatalf("catalogue inattendu: %#v", catalog)
	}

	if catalog[0].Scope != "girdra.read" || catalog[0].Input == nil || catalog[0].Output == nil {
		t.Fatalf("contrat incomplet: %#v", catalog[0])
	}

	if _, ok := registry.Resolve("missing"); ok {
		t.Fatal("un outil non enregistré ne doit pas être résolu")
	}
}

func TestNewRejectsDuplicateNamesAndInvalidScopes(t *testing.T) {
	run := func(context.Context, workflow.ToolRequest) (any, error) { return nil, nil }

	valid := Definition{Contract: Contract{Name: "sample", Scope: "girdra.read"}, Execute: run}
	if _, err := New(valid, valid); err == nil {
		t.Fatal("un nom dupliqué doit être rejeté")
	}

	valid.Scope = "admin"
	if _, err := New(valid); err == nil {
		t.Fatal("un scope inconnu doit être rejeté")
	}
}

func TestInvokePropagatesRequestOwnerIntoContext(t *testing.T) {
	registry, err := New(Definition{
		Contract: Contract{Name: "config.read", Scope: "girdra.read"},
		Execute: func(ctx context.Context, _ workflow.ToolRequest) (any, error) {
			return ownerscope.OwnerFromContext(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	value, err := registry.Invoke(context.Background(), "config.read", workflow.ToolRequest{
		OwnerID: "owner@example.test",
	})
	if err != nil || value != "owner@example.test" {
		t.Fatalf("result = %#v, error = %v", value, err)
	}

	tool, ok := registry.Resolve("config.read")
	if !ok {
		t.Fatal("registered tool was not resolved")
	}

	value, err = tool.Execute(context.Background(), workflow.ToolRequest{OwnerID: "workflow-owner"})
	if err != nil || value != "workflow-owner" {
		t.Fatalf("workflow result = %#v, error = %v", value, err)
	}
}
