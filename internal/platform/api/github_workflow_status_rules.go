package api

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

const (
	githubRepositoryWorkflowStatusMappingsConfigKey = "repositoryWorkflowStatusMappings"
	githubWorkflowActiveState                       = "active"
)

type githubWorkflowStatusRule struct {
	WorkflowIDs []int64 `json:"workflowIds"`
	// OnMerge makes the merge of a Pull Request the trigger, instead of workflows. The branch is then the one
	// that the Pull Request targets (its base), and no workflow is kept.
	OnMerge         bool     `json:"onMerge,omitempty"`
	Branch          string   `json:"branch,omitempty"`
	SourceStatusIDs []string `json:"sourceStatusIds"`
	TargetStatusID  string   `json:"targetStatusId"`
	// Paused keeps the rule and its settings but never applies it. The rule still
	// replaces the closing of items on merge: a pause must not start another automation.
	Paused bool `json:"paused,omitempty"`
}

func decodeGitHubWorkflowStatusMappings(raw string) (map[string][]githubWorkflowStatusRule, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string][]githubWorkflowStatusRule{}, nil
	}

	var mappings map[string][]githubWorkflowStatusRule
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil || mappings == nil {
		return nil, errors.New("invalid GitHub workflow status mapping")
	}

	return normalizeGitHubWorkflowStatusMappingKeys(mappings)
}

func normalizeGitHubWorkflowStatusMappingKeys(
	raw map[string][]githubWorkflowStatusRule,
) (map[string][]githubWorkflowStatusRule, error) {
	result := make(map[string][]githubWorkflowStatusRule, len(raw))
	for repository, rules := range raw {
		canonical := normalizeGitHubRepository(repository)
		if canonical == "" {
			return nil, errors.New("invalid repository key in GitHub workflow status mapping")
		}

		if _, exists := result[canonical]; exists {
			return nil, errors.New("duplicate repository key in GitHub workflow status mapping")
		}

		result[canonical] = normalizeGitHubWorkflowStatusRules(rules)
	}

	return result, nil
}

func normalizeGitHubWorkflowStatusRules(rules []githubWorkflowStatusRule) []githubWorkflowStatusRule {
	result := make([]githubWorkflowStatusRule, 0, len(rules))
	for _, rule := range rules {
		normalized := githubWorkflowStatusRule{
			WorkflowIDs:     slices.Clone(rule.WorkflowIDs),
			Branch:          strings.TrimSpace(rule.Branch),
			SourceStatusIDs: normalizeStringSet(rule.SourceStatusIDs),
			TargetStatusID:  strings.TrimSpace(rule.TargetStatusID),
			Paused:          rule.Paused,
			OnMerge:         rule.OnMerge,
		}
		if normalized.OnMerge {
			normalized.WorkflowIDs = nil
		}

		slices.Sort(normalized.WorkflowIDs)
		// Never nil: a null would reach the page as workflowIds: null.
		normalized.WorkflowIDs = append([]int64{}, slices.Compact(normalized.WorkflowIDs)...)
		result = append(result, normalized)
	}

	return result
}

func activeGitHubWorkflowStatusRules(rules []githubWorkflowStatusRule) []githubWorkflowStatusRule {
	return slices.DeleteFunc(normalizeGitHubWorkflowStatusRules(rules), func(rule githubWorkflowStatusRule) bool {
		return rule.Paused
	})
}

func normalizeStringSet(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}

	slices.Sort(result)

	return slices.Compact(result)
}

// validateGitHubWorkflowStatusRules ignores paused rules, so that a rule whose
// workflow disappeared can be paused. Resuming it validates it again.
func validateGitHubWorkflowStatusRules(
	list productivity.OrganizationList,
	workflows github.ActionWorkflows,
	rules []githubWorkflowStatusRule,
) error {
	available := make(map[int64]struct{}, len(workflows.Workflows))
	for _, workflow := range workflows.Workflows {
		if workflow.ID > 0 && workflow.State == githubWorkflowActiveState {
			available[workflow.ID] = struct{}{}
		}
	}

	statuses := make(map[string]productivity.ListStatus)
	statusOrder := make(map[string]int)

	for position, status := range list.EffectiveStatuses() {
		if status.ID != "" {
			statuses[status.ID] = status
			statusOrder[status.ID] = position
		}
	}

	for _, rule := range activeGitHubWorkflowStatusRules(rules) {
		if err := validateGitHubRuleTrigger(rule, available); err != nil {
			return err
		}

		if len(rule.SourceStatusIDs) == 0 {
			return message.GitHubRuleSourceRequired.New()
		}

		if _, ok := statuses[rule.TargetStatusID]; !ok {
			return message.GitHubRuleTargetMissing.New()
		}

		for _, statusID := range rule.SourceStatusIDs {
			if _, ok := statuses[statusID]; !ok {
				return message.GitHubRuleSourceMissing.New()
			}

			if statusID == rule.TargetStatusID {
				return message.GitHubRuleSourceIsTarget.New()
			}

			if statusOrder[statusID] >= statusOrder[rule.TargetStatusID] {
				return message.GitHubRuleBackwards.New()
			}
		}
	}

	return nil
}

// validateGitHubRuleTrigger checks the trigger of a rule: the merge of a Pull Request, or active workflows.
func validateGitHubRuleTrigger(rule githubWorkflowStatusRule, available map[int64]struct{}) error {
	if len(rule.WorkflowIDs) == 0 && !rule.OnMerge {
		return message.GitHubRuleWorkflowRequired.New()
	}

	for _, workflowID := range rule.WorkflowIDs {
		if _, ok := available[workflowID]; !ok {
			return message.GitHubRuleWorkflowMissing.New()
		}
	}

	return nil
}
