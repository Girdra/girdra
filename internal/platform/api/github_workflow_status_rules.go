package api

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"girdra.dev/girdra/internal/github"
	"girdra.dev/girdra/internal/productivity"
)

const (
	githubRepositoryWorkflowStatusMappingsConfigKey = "repositoryWorkflowStatusMappings"
	githubWorkflowActiveState                       = "active"
)

type githubWorkflowStatusRule struct {
	WorkflowIDs     []int64  `json:"workflowIds"`
	Branch          string   `json:"branch,omitempty"`
	SourceStatusIDs []string `json:"sourceStatusIds"`
	TargetStatusID  string   `json:"targetStatusId"`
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
		}
		slices.Sort(normalized.WorkflowIDs)
		normalized.WorkflowIDs = slices.Compact(normalized.WorkflowIDs)
		result = append(result, normalized)
	}

	return result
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

	for _, rule := range normalizeGitHubWorkflowStatusRules(rules) {
		if len(rule.WorkflowIDs) == 0 {
			return errors.New("sélectionnez au moins un workflow")
		}

		for _, workflowID := range rule.WorkflowIDs {
			if _, ok := available[workflowID]; !ok {
				return errors.New("un workflow sélectionné n’est plus disponible")
			}
		}

		if len(rule.SourceStatusIDs) == 0 {
			return errors.New("sélectionnez au moins un statut source")
		}

		if _, ok := statuses[rule.TargetStatusID]; !ok {
			return errors.New("le statut cible est absent de la liste")
		}

		for _, statusID := range rule.SourceStatusIDs {
			if _, ok := statuses[statusID]; !ok {
				return errors.New("un statut source est absent de la liste")
			}

			if statusID == rule.TargetStatusID {
				return errors.New("un statut source ne peut pas être le statut cible")
			}

			if statusOrder[statusID] >= statusOrder[rule.TargetStatusID] {
				return errors.New("une règle ne peut pas faire reculer un statut plus avancé")
			}
		}
	}

	return nil
}
