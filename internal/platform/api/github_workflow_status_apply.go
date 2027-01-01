package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

const githubWorkflowTransitionRunsLimit = 1000

func (h *Handler) applySuccessfulWorkflowStatusRules(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	run github.ActionRun,
) error {
	if !strings.EqualFold(run.Status, "completed") ||
		!strings.EqualFold(run.Conclusion, "success") ||
		run.WorkflowID < 1 || strings.TrimSpace(run.HeadSHA) == "" ||
		h.organization == nil || h.githubPullRequests == nil {
		return nil
	}

	listMappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return message.GitHubMappingInvalid.New()
	}

	listID := listMappings[repository]
	if listID == "" {
		return nil
	}

	ruleMappings, err := decodeGitHubWorkflowStatusMappings(
		connection.Config[githubRepositoryWorkflowStatusMappingsConfigKey],
	)
	if err != nil {
		return message.GitHubRulesInvalid.New()
	}

	rules := activeGitHubWorkflowStatusRules(ruleMappings[repository])
	if len(rules) == 0 {
		return nil
	}

	workflows, matching, err := h.matchingGitHubWorkflowRules(ctx, owner, repository, rules, run)
	if err != nil {
		return err
	}

	if len(matching) == 0 {
		return nil
	}

	list, err := h.organization.GetList(ctx, owner, listID)
	if err != nil {
		return err
	}

	validRules, ruleFailures := applicableGitHubWorkflowRules(list, workflows, repository, matching)
	if len(validRules) == 0 {
		return ruleFailures
	}

	workspace, err := h.pullRequestWebhookWorkspace(ctx, owner, connection, repository)
	if err != nil || workspace == "" {
		return err
	}

	candidates, err := h.workflowTransitionCandidates(
		ctx, owner, connection, repository, workspace, listID, list, validRules, run,
	)
	if err != nil {
		return err
	}

	var itemFailures []error

	for _, candidate := range candidates {
		if err := h.applyFirstMatchingWorkflowRule(
			ctx, owner, listID, list, candidate.item, candidate.publicID, validRules, run, workflows,
		); err != nil {
			itemFailures = append(itemFailures, err)
		}
	}

	return errors.Join(ruleFailures, errors.Join(itemFailures...))
}

func (h *Handler) applyFirstMatchingWorkflowRule(
	ctx context.Context,
	owner string,
	_ string,
	list productivity.OrganizationList,
	item productivity.Item,
	publicID string,
	rules []githubWorkflowStatusRule,
	run github.ActionRun,
	workflows github.ActionWorkflows,
) error {
	for _, rule := range rules {
		if !slices.Contains(rule.SourceStatusIDs, itemStatusID(list, item.Status)) {
			continue
		}

		marker := githubWorkflowTransitionMarker(run.Repository, run.ID, rule)

		comments, err := h.organization.SearchItemComments(ctx, owner, item.ID, marker, false, "", 100)
		if err != nil {
			return message.GitHubTransitionFailed.Wrap(err, "item", publicID)
		}

		commentExists := pageHasCommentMarker(comments.Items, marker)

		target, ok := githubStatusByID(list, rule.TargetStatusID)
		if !ok {
			return message.GitHubTransitionStatusMissing.New("item", publicID)
		}

		if err := h.applyWorkflowStatusTransition(
			ctx, owner, item, target, run, workflows, rule, marker, commentExists,
		); err != nil {
			return message.GitHubTransitionFailed.Wrap(err, "item", publicID)
		}

		return nil
	}

	return nil
}

func applicableGitHubWorkflowRules(
	list productivity.OrganizationList,
	workflows github.ActionWorkflows,
	repository string,
	rules []githubWorkflowStatusRule,
) ([]githubWorkflowStatusRule, error) {
	valid := make([]githubWorkflowStatusRule, 0, len(rules))

	var failures []error

	for _, rule := range rules {
		if err := validateGitHubWorkflowStatusRules(list, workflows, []githubWorkflowStatusRule{rule}); err != nil {
			failures = append(failures, message.GitHubRulesRefused.Wrap(err, "repository", repository))

			continue
		}

		valid = append(valid, rule)
	}

	return valid, errors.Join(failures...)
}

func (h *Handler) matchingGitHubWorkflowRules(
	ctx context.Context,
	owner, repository string,
	rules []githubWorkflowStatusRule,
	run github.ActionRun,
) (github.ActionWorkflows, []githubWorkflowStatusRule, error) {
	workflows, err := h.githubActions.GetWorkflows(ctx, owner, repository)
	if err != nil {
		return github.ActionWorkflows{}, nil, err
	}

	matching := make([]githubWorkflowStatusRule, 0, len(rules))
	for _, rule := range rules {
		if !slices.Contains(rule.WorkflowIDs, run.WorkflowID) ||
			(rule.Branch != "" && !strings.EqualFold(rule.Branch, run.Branch)) {
			continue
		}

		ready, err := h.githubWorkflowRuleSucceededOnCommit(ctx, owner, repository, rule, run)
		if err != nil {
			return github.ActionWorkflows{}, nil, err
		}

		if ready {
			matching = append(matching, rule)
		}
	}

	return workflows, matching, nil
}

func (h *Handler) githubRunContainsCommit(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository, commit, runHeadSHA string,
) (bool, error) {
	return h.newGitHubRunCommitComparer(owner, connection, repository, runHeadSHA).contains(ctx, commit)
}

func (h *Handler) githubWorkflowRuleSucceededOnCommit(
	ctx context.Context,
	owner, repository string,
	rule githubWorkflowStatusRule,
	current github.ActionRun,
) (bool, error) {
	for _, workflowID := range rule.WorkflowIDs {
		if workflowID == current.WorkflowID {
			continue
		}

		runs, err := h.githubActions.ListRuns(ctx, owner, repository, workflowID, githubWorkflowTransitionRunsLimit)
		if err != nil {
			return false, err
		}

		found := false

		for _, run := range runs {
			if run.HeadSHA == current.HeadSHA &&
				strings.EqualFold(run.Status, "completed") &&
				strings.EqualFold(run.Conclusion, "success") &&
				(rule.Branch == "" || strings.EqualFold(rule.Branch, run.Branch)) {
				found = true

				break
			}
		}

		if !found {
			return false, nil
		}
	}

	return true, nil
}

func itemStatusID(list productivity.OrganizationList, name string) string {
	for _, status := range list.EffectiveStatuses() {
		if status.Name == name {
			return status.ID
		}
	}

	return ""
}

func githubStatusByID(
	list productivity.OrganizationList,
	id string,
) (productivity.ListStatus, bool) {
	for _, status := range list.EffectiveStatuses() {
		if status.ID == id {
			return status, true
		}
	}

	return productivity.ListStatus{}, false
}

func (h *Handler) applyWorkflowStatusTransition(
	ctx context.Context,
	owner string,
	item productivity.Item,
	target productivity.ListStatus,
	run github.ActionRun,
	workflows github.ActionWorkflows,
	rule githubWorkflowStatusRule,
	marker string,
	commentExists bool,
) error {
	before := item

	if target.Group.IsFinal() {
		completedAt := run.UpdatedAt.UTC()
		if completedAt.IsZero() {
			completedAt = run.CreatedAt.UTC()
		}

		item.CompletedAt = &completedAt
	} else {
		item.CompletedAt = nil
	}

	item.Status = target.Name

	var (
		comment productivity.ItemComment
		err     error
	)

	if !commentExists {
		body := githubWorkflowTransitionComment(run, workflows, rule, before.Status, target.Name, marker)

		comment, err = h.organization.CreateItemComment(ctx, owner, item.ID, body)
		if err != nil {
			return fmt.Errorf("the workflow activity was not saved: %w", err)
		}
	}

	updated, err := h.organization.UpdateItem(ctx, item)
	if err != nil {
		if !commentExists {
			if _, archiveErr := h.organization.ArchiveItemComment(
				ctx, owner, before.ID, comment.ID, comment.Version, false,
			); archiveErr != nil {
				return errors.Join(
					err,
					fmt.Errorf("the activity of the refused transition was not archived: %w", archiveErr),
				)
			}
		}

		return err
	}

	if _, err := h.applyStatusRecurrence(ctx, owner, before, updated); err != nil {
		return err
	}

	return nil
}

func githubWorkflowTransitionComment(
	run github.ActionRun,
	workflows github.ActionWorkflows,
	rule githubWorkflowStatusRule,
	from, to string,
	marker string,
) string {
	names := make([]string, 0, len(rule.WorkflowIDs))
	for _, id := range rule.WorkflowIDs {
		for _, workflow := range workflows.Workflows {
			if workflow.ID == id {
				names = append(names, workflow.Name)

				break
			}
		}
	}

	if len(names) == 0 {
		names = append(names, run.Name)
	}

	return fmt.Sprintf(
		"Moved from **%s** to **%s** by the workflow %s (run [#%d](%s)).",
		from, to, strings.Join(names, ", "), run.RunNumber, safeGitHubRunURL(run.URL),
	) + "\n\n<!-- " + marker + " -->"
}

func githubWorkflowTransitionMarker(
	repository string,
	runID int64,
	rule githubWorkflowStatusRule,
) string {
	normalized, _ := json.Marshal(normalizeGitHubWorkflowStatusRules([]githubWorkflowStatusRule{rule})[0])
	sum := sha256.Sum256(append([]byte(fmt.Sprintf("%s:%d:", strings.ToLower(repository), runID)), normalized...))

	return "house-github-workflow-transition:" + hex.EncodeToString(sum[:])
}

func pageHasCommentMarker(comments []productivity.ItemComment, marker string) bool {
	return slices.ContainsFunc(comments, func(comment productivity.ItemComment) bool {
		return strings.Contains(comment.Body, marker)
	})
}

func safeGitHubRunURL(value string) string {
	if strings.HasPrefix(value, "https://github.com/") {
		return value
	}

	return "https://github.com"
}
