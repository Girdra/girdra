package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"girdra.dev/girdra/internal/connector"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/github"
	"girdra.dev/girdra/internal/productivity"
)

// githubWorkflowMergeClockSkew tolerates a small clock difference between the
// merge date of a Pull Request and the creation date of a run.
const githubWorkflowMergeClockSkew = time.Minute

// workflowTransitionCandidate is an item that a successful run may move: it
// is in the mapped list, in a source status of a rule, and referenced by a
// merged Pull Request whose merge commit is in the run.
type workflowTransitionCandidate struct {
	publicID string
	item     productivity.Item
}

// workflowTransitionCandidates selects the items to move when the webhook is
// received. Items are read locally first and GitHub is asked whether the run
// contains a merge commit only for the Pull Requests that still reference a
// movable item: comparing every merged Pull Request of the repository made
// the webhook take about a minute before moving any card.
//
//nolint:gocognit // The selection keeps local filters before the GitHub calls.
func (h *Handler) workflowTransitionCandidates(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository, workspace, listID string,
	list productivity.OrganizationList,
	rules []githubWorkflowStatusRule,
	run github.ActionRun,
) ([]workflowTransitionCandidate, error) {
	pulls, err := h.githubPullRequests.List(ctx, owner, workspace, github.PullRequestFilter{Repository: repository})
	if err != nil {
		return nil, fmt.Errorf("pull requests GitHub illisibles pour les transitions de workflow : %w", err)
	}

	sources := map[string]bool{}

	for _, rule := range rules {
		for _, id := range rule.SourceStatusIDs {
			sources[id] = true
		}
	}

	items := newWorkflowItemLookup(h, owner)
	comparer := h.newGitHubRunCommitComparer(owner, connection, repository, run.HeadSHA)
	selected := map[string]bool{}
	candidates := []workflowTransitionCandidate{}

	for _, pull := range pulls {
		if !pull.Merged || pull.MergeCommitSHA == "" || mergedAfterRun(pull, run) {
			continue
		}

		references := github.ItemReferences(pull.Title, pull.Body)
		movable := make([]workflowTransitionCandidate, 0, len(references))
		missing := []string{}

		for _, reference := range references {
			if selected[reference.PublicID] {
				continue
			}

			item, found, err := items.get(ctx, reference.PublicID)
			if err != nil {
				return nil, err
			}

			if !found {
				missing = append(missing, reference.PublicID)

				continue
			}

			if item.ListID != listID || item.ArchivedAt != nil || item.Resource != nil ||
				!sources[itemStatusID(list, item.Status)] {
				continue
			}

			movable = append(movable, workflowTransitionCandidate{publicID: reference.PublicID, item: item})
		}

		if len(movable) == 0 && len(missing) == 0 {
			continue
		}

		contains, err := comparer.contains(ctx, pull.MergeCommitSHA)
		if err != nil {
			return nil, err
		}

		if !contains {
			continue
		}

		// An unknown reference stays visible in the synchronization errors
		// without retrying the delivery: a retry would not create the item
		// and would delay the other cards.
		for _, publicID := range missing {
			h.saveGitHubSyncError(ctx, connection.ID, repository, fmt.Sprintf(
				"Item Girdra %s référencé par la PR #%d introuvable pour la transition du workflow.",
				publicID, pull.Number,
			))
		}

		for _, candidate := range movable {
			selected[candidate.publicID] = true
			candidates = append(candidates, candidate)
		}
	}

	return candidates, nil
}

// mergedAfterRun reports a Pull Request merged after the run was created: its
// merge commit cannot be an ancestor of the run's head commit.
func mergedAfterRun(pull github.PullRequest, run github.ActionRun) bool {
	return pull.MergedAt != nil && !run.CreatedAt.IsZero() &&
		pull.MergedAt.After(run.CreatedAt.Add(githubWorkflowMergeClockSkew))
}

type workflowItemLookup struct {
	handler *Handler
	owner   string
	values  map[string]productivity.Item
	missing map[string]bool
}

func newWorkflowItemLookup(handler *Handler, owner string) *workflowItemLookup {
	return &workflowItemLookup{
		handler: handler, owner: owner,
		values: map[string]productivity.Item{}, missing: map[string]bool{},
	}
}

func (l *workflowItemLookup) get(ctx context.Context, publicID string) (productivity.Item, bool, error) {
	if item, ok := l.values[publicID]; ok {
		return item, true, nil
	}

	if l.missing[publicID] {
		return productivity.Item{}, false, nil
	}

	item, err := l.handler.organization.GetItemByPublicID(ctx, l.owner, publicID)
	if errors.Is(err, domain.ErrNotFound) {
		l.missing[publicID] = true

		return productivity.Item{}, false, nil
	}

	if err != nil {
		return productivity.Item{}, false, fmt.Errorf("lecture de l’item Girdra %s impossible : %w", publicID, err)
	}

	l.values[publicID] = item

	return item, true, nil
}

// githubRunCommitComparer answers whether a run contains a commit, with one
// access token and one GitHub comparison per commit for the whole delivery.
type githubRunCommitComparer struct {
	handler    *Handler
	owner      string
	connection connector.Connector
	repository string
	head       string
	token      string
	results    map[string]bool
}

func (h *Handler) newGitHubRunCommitComparer(
	owner string,
	connection connector.Connector,
	repository, head string,
) *githubRunCommitComparer {
	return &githubRunCommitComparer{
		handler: h, owner: owner, connection: connection,
		repository: repository, head: head, results: map[string]bool{},
	}
}

func (c *githubRunCommitComparer) contains(ctx context.Context, commit string) (bool, error) {
	if strings.EqualFold(commit, c.head) {
		return true, nil
	}

	if result, ok := c.results[commit]; ok {
		return result, nil
	}

	if c.token == "" {
		connection, token, err := c.handler.githubAccessToken(ctx, c.owner, c.connection)
		if err != nil {
			return false, err
		}

		c.connection, c.token = connection, token
	}

	parts := strings.SplitN(c.repository, "/", 2)
	if len(parts) != 2 {
		return false, errors.New("dépôt GitHub invalide pour la comparaison des commits")
	}

	comparison, err := c.handler.githubAPIClient().CompareCommits(ctx, c.token, parts[0], parts[1], commit, c.head)
	if err != nil {
		return false, fmt.Errorf("comparaison des commits du workflow et de la Pull Request impossible : %w", err)
	}

	result := slices.Contains([]string{"ahead", "identical"}, comparison.Status)
	c.results[commit] = result

	return result, nil
}
