package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/recurrence"
)

type recurrenceMCPRepository struct {
	rule recurrence.Rule
}

func (r *recurrenceMCPRepository) Create(_ context.Context, rule recurrence.Rule) error {
	r.rule = rule

	return nil
}

func (r *recurrenceMCPRepository) Get(_ context.Context, id string) (recurrence.Rule, error) {
	if r.rule.ID != id {
		return recurrence.Rule{}, domain.ErrNotFound
	}

	return r.rule, nil
}

func (r *recurrenceMCPRepository) ListActive(context.Context) ([]recurrence.Rule, error) {
	return []recurrence.Rule{r.rule}, nil
}

func (r *recurrenceMCPRepository) ListByTarget(
	context.Context,
	string,
	recurrence.Target,
	string,
) ([]recurrence.Rule, error) {
	return nil, nil
}

func (r *recurrenceMCPRepository) Update(_ context.Context, rule recurrence.Rule) error {
	r.rule = rule

	return nil
}

type recurrenceMCPOrganizationRepository struct {
	productivity.OrganizationRepository
	list productivity.OrganizationList
}

func (r recurrenceMCPOrganizationRepository) GetOrganizationList(
	context.Context,
	string,
	string,
) (productivity.OrganizationList, error) {
	return r.list, nil
}

type recurrenceMCPOccurrences struct{}

func (recurrenceMCPOccurrences) CreateIfAbsent(context.Context, recurrence.Occurrence) (bool, error) {
	return true, nil
}

func (recurrenceMCPOccurrences) CountByRule(context.Context, string) (int, error) { return 0, nil }
func (recurrenceMCPOccurrences) LastByRule(context.Context, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (recurrenceMCPOccurrences) Get(context.Context, string, time.Time) (recurrence.Occurrence, bool, error) {
	return recurrence.Occurrence{}, false, nil
}

type recurrenceMCPClock struct{}

func (recurrenceMCPClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func TestRecurrenceMCPUsesAuthenticatedOwnerAndPersistsRuleContract(t *testing.T) {
	repository := &recurrenceMCPRepository{}
	service := withTestSecurityAudit(
		NewCutoverRuntime(nil, nil, nil, nil, nil),
	)
	service.WithRecurrence(recurrence.NewService(repository, recurrenceMCPOccurrences{}, recurrenceMCPClock{}))

	response := callMCPTool(t, service, mcpauth.Token{
		Subject: "authenticated-owner",
		Scopes:  []string{mcpauth.ScopeRead, mcpauth.ScopeWrite},
	}, "girdra_save_recurrence_rule", `{
		"workspaceId":"workspace",
		"target":"task",
		"targetId":"target",
		"itemId":"item",
		"listId":"list",
		"title":"Task",
		"body":"Details",
		"route":"/lists/list",
		"timezone":"UTC",
		"strategy":"reuse_task",
		"nextStatus":"To do",
		"frequency":"weekly",
		"interval":2,
		"weekdays":[1,5],
		"startAt":"2026-01-01T00:00:00Z"
	}`)

	var result struct {
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		t.Fatal(err)
	}

	if result.IsError {
		t.Fatalf("save recurrence MCP tool failed: %s", response)
	}

	rule := repository.rule
	if rule.ID == "" || rule.OwnerID != "authenticated-owner" || rule.WorkspaceID != "workspace" ||
		rule.ItemID != "item" || rule.ListID != "list" || rule.Title != "Task" ||
		rule.Body != "Details" || rule.Route != "/lists/list" || rule.Strategy != recurrence.ReuseTask ||
		rule.NextStatus != "To do" || rule.Frequency != recurrence.Weekly ||
		rule.Interval != 2 || len(rule.Weekdays) != 2 || rule.Weekdays[0] != time.Monday ||
		rule.Weekdays[1] != time.Friday {
		t.Fatalf("MCP rule payload was not faithfully persisted: %+v", rule)
	}
}

func TestRecurrenceMCPValidatesAndPersistsTriggerStatus(t *testing.T) {
	repository := &recurrenceMCPRepository{}
	service := withTestSecurityAudit(NewCutoverRuntime(nil, nil, nil, nil, nil))
	service.WithOrganization(productivity.NewOrganizationService(
		recurrenceMCPOrganizationRepository{
			list: productivity.OrganizationList{
				ID:       "list",
				Statuses: []productivity.ListStatus{{Name: "Review"}},
			},
		},
		recurrenceMCPClock{},
	))
	service.WithRecurrence(recurrence.NewService(repository, recurrenceMCPOccurrences{}, recurrenceMCPClock{}))

	token := mcpauth.Token{
		Subject: "authenticated-owner",
		Scopes:  []string{mcpauth.ScopeRead, mcpauth.ScopeWrite},
	}
	arguments := `{
		"workspaceId":"workspace",
		"target":"task",
		"targetId":"item",
		"listId":"list",
		"title":"Task",
		"timezone":"UTC",
		"strategy":"new_task",
		"frequency":"daily",
		"interval":1,
		"startAt":"2026-01-01T00:00:00Z",
		"triggerStatus":"Review"
	}`

	response := callMCPTool(t, service, token, "girdra_save_recurrence_rule", arguments)

	var result struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		t.Fatal(err)
	}

	if result.Result.IsError || repository.rule.TriggerStatus != "Review" ||
		repository.rule.Strategy != recurrence.NewTask ||
		repository.rule.OwnerID != "authenticated-owner" {
		t.Fatalf("status trigger was not saved through MCP: response=%s rule=%+v", response, repository.rule)
	}

	invalid := `{
		"workspaceId":"workspace",
		"target":"task",
		"targetId":"item",
		"listId":"list",
		"title":"Task",
		"timezone":"UTC",
		"strategy":"new_task",
		"frequency":"daily",
		"interval":1,
		"startAt":"2026-01-01T00:00:00Z",
		"triggerStatus":"Removed"
	}`

	response = callMCPTool(t, service, token, "girdra_save_recurrence_rule", invalid)
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		t.Fatal(err)
	}

	if !result.Result.IsError || repository.rule.TriggerStatus != "Review" {
		t.Fatalf("unknown status should fail without changing the saved rule: response=%s rule=%+v",
			response, repository.rule)
	}
}
