package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizedMergeRuleSerializesAnEmptyWorkflowList(t *testing.T) {
	rules := normalizeGitHubWorkflowStatusRules([]githubWorkflowStatusRule{{
		OnMerge: true, SourceStatusIDs: []string{"todo"}, TargetStatusID: "done",
	}})

	encoded, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(encoded), `"workflowIds":[]`) {
		t.Fatalf("rules = %s, want workflowIds as an empty list", encoded)
	}
}
