package api

import (
	"reflect"
	"testing"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestValidateGitHubWorkflowStatusRulesAllowsMultipleSourcesAndRequiredWorkflows(t *testing.T) {
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "deployed", Name: "Deployed", Group: productivity.StatusActive},
		{ID: "testing", Name: "A tester", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}}
	workflows := github.ActionWorkflows{Workflows: []github.ActionWorkflow{
		{ID: 10, Name: "Pre-production promotion", State: "active"},
		{ID: 20, Name: "Promotion production", State: "active"},
	}}
	rules := []githubWorkflowStatusRule{{
		WorkflowIDs:     []int64{10, 20},
		SourceStatusIDs: []string{"deployed", "testing"},
		TargetStatusID:  "done",
	}}

	if err := validateGitHubWorkflowStatusRules(list, workflows, rules); err != nil {
		t.Fatalf("valid workflow status rule rejected: %v", err)
	}
}

func TestValidateGitHubWorkflowStatusRulesRejectsUnknownWorkflowAndStatuses(t *testing.T) {
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "testing", Name: "A tester", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}}
	workflows := github.ActionWorkflows{Workflows: []github.ActionWorkflow{
		{ID: 10, Name: "Promotion production", State: "active"},
	}}
	tests := []struct {
		name string
		rule githubWorkflowStatusRule
	}{
		{
			name: "unknown workflow",
			rule: githubWorkflowStatusRule{
				WorkflowIDs: []int64{11}, SourceStatusIDs: []string{"testing"}, TargetStatusID: "done",
			},
		},
		{
			name: "unknown source",
			rule: githubWorkflowStatusRule{
				WorkflowIDs: []int64{10}, SourceStatusIDs: []string{"removed"}, TargetStatusID: "done",
			},
		},
		{
			name: "unknown target",
			rule: githubWorkflowStatusRule{
				WorkflowIDs: []int64{10}, SourceStatusIDs: []string{"testing"}, TargetStatusID: "removed",
			},
		},
		{
			name: "advanced source",
			rule: githubWorkflowStatusRule{
				WorkflowIDs: []int64{10}, SourceStatusIDs: []string{"done"}, TargetStatusID: "testing",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateGitHubWorkflowStatusRules(
				list,
				workflows,
				[]githubWorkflowStatusRule{test.rule},
			); err == nil {
				t.Fatal("invalid rule was accepted")
			}
		})
	}
}

func TestNormalizeGitHubWorkflowStatusRulesTrimsAndDeduplicates(t *testing.T) {
	got := normalizeGitHubWorkflowStatusRules([]githubWorkflowStatusRule{{
		WorkflowIDs:     []int64{2, 1, 2},
		Branch:          " main ",
		SourceStatusIDs: []string{" testing ", "", "testing", "deployed"},
		TargetStatusID:  " done ",
	}})

	want := []githubWorkflowStatusRule{{
		WorkflowIDs:     []int64{1, 2},
		Branch:          "main",
		SourceStatusIDs: []string{"deployed", "testing"},
		TargetStatusID:  "done",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized rules = %+v, want %+v", got, want)
	}
}
