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

func TestListImportMCPAddressRules(t *testing.T) {
	repo := &organizationMCPRepo{
		lists: map[string]productivity.OrganizationList{}, items: map[string]productivity.Item{},
	}
	service := withTestSecurityAudit(NewCutoverRuntime(nil, nil, nil, nil, nil)).
		WithOrganization(productivity.NewOrganizationService(repo, productivityMCPClock{}))
	write := mcpauth.Token{Subject: "owner", Scopes: []string{mcpauth.ScopeWrite}}

	for name, input := range map[string]string{
		"neither":  `{}`,
		"both":     `{"bundle":{},"url":"https://house.example/x"}`,
		"disabled": `{"url":"https://house.example/x"}`,
	} {
		result := callMCPTool(t, service, write, "girdra_import_list", input)
		if !strings.Contains(result, `"isError":true`) || len(repo.lists) != 0 {
			t.Errorf("%s: %s", name, result)
		}
	}

	if result := callMCPTool(t, service, write, "girdra_import_list",
		`{"url":"https://house.example/mcp/exports/secret-token"}`); strings.Contains(result, "secret-token") {
		t.Errorf("error repeats the token: %s", result)
	}
}
