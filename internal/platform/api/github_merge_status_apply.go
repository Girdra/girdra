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
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// applyMergeStatusRules moves the items mentioned by a merged Pull Request with the rules that the merge
// triggers. The branch of a rule is the one that the Pull Request targets. Like the rules of workflows, the
// first rule whose source status holds the item applies, and a comment records the move once.
func (h *Handler) applyMergeStatusRules(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	pull github.PullRequest,
) error {
	listMappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil //nolint:nilerr // A malformed mapping never moves an item.
	}

	listID := listMappings[repository]
	if listID == "" {
		return nil
	}

	ruleMappings, err := decodeGitHubWorkflowStatusMappings(
		connection.Config[githubRepositoryWorkflowStatusMappingsConfigKey],
	)
	if err != nil {
		return nil //nolint:nilerr // A malformed ruleset never moves an item.
	}

	rules := slices.DeleteFunc(
		activeGitHubWorkflowStatusRules(ruleMappings[repository]),
		func(rule githubWorkflowStatusRule) bool {
			return !rule.OnMerge || (rule.Branch != "" && !strings.EqualFold(rule.Branch, pull.BaseRef))
		},
	)
	if len(rules) == 0 {
		return nil
	}

	list, err := h.organization.GetList(ctx, owner, listID)
	if err != nil {
		return err
	}

	valid, ruleFailures := applicableGitHubWorkflowRules(list, github.ActionWorkflows{}, repository, rules)
	if len(valid) == 0 {
		return ruleFailures
	}

	items := newWorkflowItemLookup(h, owner)
	failures := []error{ruleFailures}

	for _, reference := range github.ItemReferences(pull.Title, pull.Body) {
		item, found, err := items.get(ctx, reference.PublicID)
		if err != nil {
			failures = append(failures, err)

			continue
		}

		if !found || item.ListID != listID || item.ArchivedAt != nil || item.Resource != nil {
			continue
		}

		if err := h.applyFirstMatchingMergeRule(
			ctx,
			owner,
			list,
			item,
			reference.PublicID,
			valid,
			repository,
			pull,
		); err != nil {
			failures = append(failures, err)
		}
	}

	return errors.Join(failures...)
}

func (h *Handler) applyFirstMatchingMergeRule(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	item productivity.Item,
	publicID string,
	rules []githubWorkflowStatusRule,
	repository string,
	pull github.PullRequest,
) error {
	for _, rule := range rules {
		if !slices.Contains(rule.SourceStatusIDs, itemStatusID(list, item.Status)) {
			continue
		}

		target, ok := githubStatusByID(list, rule.TargetStatusID)
		if !ok {
			return message.GitHubTransitionStatusMissing.New("item", publicID)
		}

		marker := githubMergeTransitionMarker(repository, pull.Number, rule)

		comments, err := h.organization.SearchItemComments(ctx, owner, item.ID, marker, false, "", 100)
		if err != nil {
			return message.GitHubTransitionFailed.Wrap(err, "item", publicID)
		}

		if pageHasCommentMarker(comments.Items, marker) {
			return nil
		}

		if err := h.applyMergeStatusTransition(ctx, owner, item, target, pull, marker); err != nil {
			return message.GitHubTransitionFailed.Wrap(err, "item", publicID)
		}

		return nil
	}

	return nil
}

func (h *Handler) applyMergeStatusTransition(
	ctx context.Context,
	owner string,
	item productivity.Item,
	target productivity.ListStatus,
	pull github.PullRequest,
	marker string,
) error {
	before := item

	if target.Group.IsFinal() {
		completedAt := time.Now().UTC()
		if pull.MergedAt != nil {
			completedAt = pull.MergedAt.UTC()
		}

		item.CompletedAt = &completedAt
	} else {
		item.CompletedAt = nil
	}

	item.Status = target.Name

	body := fmt.Sprintf(
		"Moved from **%s** to **%s** by the merge of the pull request [#%d](%s).",
		before.Status, target.Name, pull.Number, safeGitHubPullRequestURL(pull.URL),
	) + "\n\n<!-- " + marker + " -->"

	comment, err := h.organization.CreateItemComment(ctx, owner, item.ID, body)
	if err != nil {
		return fmt.Errorf("the merge activity was not saved: %w", err)
	}

	updated, err := h.organization.UpdateItem(ctx, item)
	if err != nil {
		if _, archiveErr := h.organization.ArchiveItemComment(
			ctx, owner, before.ID, comment.ID, comment.Version, false,
		); archiveErr != nil {
			return errors.Join(
				err,
				fmt.Errorf("the activity of the refused transition was not archived: %w", archiveErr),
			)
		}

		return err
	}

	_, err = h.applyStatusRecurrence(ctx, owner, before, updated)

	return err
}

func githubMergeTransitionMarker(repository string, number int, rule githubWorkflowStatusRule) string {
	normalized, _ := json.Marshal(normalizeGitHubWorkflowStatusRules([]githubWorkflowStatusRule{rule})[0])
	sum := sha256.Sum256(
		append([]byte(fmt.Sprintf("%s:merge:%d:", strings.ToLower(repository), number)), normalized...),
	)

	return "girdra-github-merge-transition:" + hex.EncodeToString(sum[:])
}

func safeGitHubPullRequestURL(value string) string {
	if strings.HasPrefix(value, "https://github.com/") {
		return value
	}

	return "https://github.com"
}
