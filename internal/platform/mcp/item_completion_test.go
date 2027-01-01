package mcp

import (
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestItemCompletionMCPClosesAnItem(t *testing.T) {
	repo := &organizationMCPRepo{
		lists: map[string]productivity.OrganizationList{
			"list-1": {
				ID: "list-1", OwnerID: "owner-a", Version: 1,
				Statuses: []productivity.ListStatus{
					{Name: "To do", Group: productivity.StatusActive},
					{Name: "Done", Group: productivity.StatusDone},
				},
			},
		},
		items: map[string]productivity.Item{
			"item-1": {
				ID: "item-1", ListID: "list-1", OwnerID: "owner-a",
				Type: "Task", Title: "Clean", Status: "To do", Version: 1,
			},
		},
	}
	organization := productivity.NewOrganizationService(
		repo, productivityMCPClock{}, organizationMCPSourceResolver{},
	)
	service := withTestSecurityAudit(NewCutoverRuntime(nil, nil, nil, nil, nil)).
		WithOrganization(organization).WithItemCompletion(
		itemcompletion.New(organization, nil, productivityMCPClock{}),
	)

	result := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_complete_item",
		`{"itemId":"item-1","version":1,"occurredAt":"2026-11-15T09:30:00Z"}`,
	)
	if strings.Contains(result, "isError") || !strings.Contains(result, "Done") {
		t.Fatalf("MCP completion failed: %s", result)
	}

	if repo.items["item-1"].Status != "Done" || repo.items["item-1"].Version != 2 {
		t.Fatalf("item was not completed: %+v", repo.items["item-1"])
	}
}
