package api

import (
	"encoding/json"
	"errors"
	"strings"

	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

const githubRepositoryStatusMappingsConfigKey = "repositoryStatusMappings"

type githubIssueStatusMapping struct {
	Open   string `json:"open"`
	Closed string `json:"closed"`
}

func decodeGitHubStatusMappings(raw string) (map[string]githubIssueStatusMapping, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]githubIssueStatusMapping{}, nil
	}

	var result map[string]githubIssueStatusMapping
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result == nil {
		return nil, errors.New("invalid GitHub status mapping")
	}

	return normalizeGitHubStatusMappingKeys(result)
}

func normalizeGitHubStatusMappingKeys(
	raw map[string]githubIssueStatusMapping,
) (map[string]githubIssueStatusMapping, error) {
	result := make(map[string]githubIssueStatusMapping, len(raw))
	for repository, mapping := range raw {
		canonical := normalizeGitHubRepository(repository)
		if canonical == "" {
			return nil, errors.New("invalid repository key in GitHub status mapping")
		}

		if _, exists := result[canonical]; exists {
			return nil, errors.New("duplicate repository key in GitHub status mapping")
		}

		result[canonical] = mapping
	}

	return result, nil
}

// defaultGitHubIssueStatusMapping provides a visible, stable upgrade path for
// connectors created before status mapping existed.
func defaultGitHubIssueStatusMapping(list productivity.OrganizationList) githubIssueStatusMapping {
	statuses := list.EffectiveStatuses()

	result := githubIssueStatusMapping{}
	for _, status := range statuses {
		if result.Open == "" && status.Group == productivity.StatusActive {
			result.Open = status.ID
		}

		if result.Closed == "" && status.Group == productivity.StatusDone {
			result.Closed = status.ID
		}
	}

	if result.Closed == "" {
		for _, status := range statuses {
			if status.Group == productivity.StatusClosed {
				result.Closed = status.ID

				break
			}
		}
	}

	if result.Open == "" && len(statuses) > 0 {
		result.Open = statuses[0].ID
	}

	if result.Closed == "" && len(statuses) > 0 {
		result.Closed = statuses[len(statuses)-1].ID
	}

	return result
}

func resolveGitHubIssueStatus(
	list productivity.OrganizationList,
	mapping githubIssueStatusMapping,
	state string,
) (string, error) {
	statusID := mapping.Open
	if state == githubStateClosed {
		statusID = mapping.Closed
	} else if state != "open" {
		return "", message.GitHubStateUnsupported.New()
	}

	if statusID == "" {
		return "", message.GitHubTargetStatusMissing.New()
	}

	for _, status := range list.EffectiveStatuses() {
		if status.ID == statusID {
			return status.Name, nil
		}
	}

	return "", message.GitHubTargetStatusDeleted.New()
}

func validateGitHubIssueStatusMapping(list productivity.OrganizationList, mapping githubIssueStatusMapping) error {
	if _, err := resolveGitHubIssueStatus(list, mapping, "open"); err != nil {
		return err
	}

	if _, err := resolveGitHubIssueStatus(list, mapping, "closed"); err != nil {
		return err
	}

	return nil
}
