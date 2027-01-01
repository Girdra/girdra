package mcp

import (
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestListImportMCPRequiresWriteScopeAndValidBundle(t *testing.T) {
	repo := &organizationMCPRepo{
		lists: map[string]productivity.OrganizationList{}, items: map[string]productivity.Item{},
	}
	service := withTestSecurityAudit(NewCutoverRuntime(nil, nil, nil, nil, nil)).
		WithOrganization(productivity.NewOrganizationService(repo, productivityMCPClock{}))
	read := mcpauth.Token{Subject: "owner", Scopes: []string{mcpauth.ScopeRead}}
	write := mcpauth.Token{Subject: "owner", Scopes: []string{mcpauth.ScopeWrite}}

	if result := callMCPTool(
		t,
		service,
		read,
		"girdra_import_list",
		`{"bundle":{}}`,
	); !strings.Contains(
		result,
		"isError",
	) {
		t.Fatalf("read scope imported a list: %s", result)
	}

	if result := callMCPTool(
		t,
		service,
		write,
		"girdra_import_list",
		`{"bundle":{"format":"other"}}`,
	); !strings.Contains(
		result,
		`"isError":true`,
	) ||
		len(repo.lists) != 0 {
		t.Fatalf("invalid bundle was accepted: %s", result)
	}
}
