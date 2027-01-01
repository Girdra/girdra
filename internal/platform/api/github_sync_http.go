package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/productivity"
)

type githubIssueSyncInput struct {
	ID   string `path:"id"`
	Body struct {
		Repository string `json:"repository" required:"false"`
	}
}

type githubIssueSyncOutput struct {
	Body githubSyncRunDTO
}

type githubIssueSyncLock struct {
	mu   sync.Mutex
	refs int
}

var girdraIssueMarker = regexp.MustCompile(`(?m)^[ \t]*<!--\s*house:item-id=[^>]*-->[ \t]*(?:\r?\n)?`)

func (h *Handler) lockGitHubIssue(owner, repository string, number int) func() {
	key := fmt.Sprintf("%s|%s|%d", owner, repository, number)

	h.githubIssueLocksMu.Lock()
	if h.githubIssueLocks == nil {
		h.githubIssueLocks = map[string]*githubIssueSyncLock{}
	}

	lock := h.githubIssueLocks[key]
	if lock == nil {
		lock = &githubIssueSyncLock{}
		h.githubIssueLocks[key] = lock
	}

	lock.refs++
	h.githubIssueLocksMu.Unlock()

	lock.mu.Lock()

	return func() {
		lock.mu.Unlock()
		h.githubIssueLocksMu.Lock()

		lock.refs--
		if lock.refs == 0 {
			delete(h.githubIssueLocks, key)
		}
		h.githubIssueLocksMu.Unlock()
	}
}

func stripGirdraIssueMarker(body string) string {
	return strings.TrimSpace(girdraIssueMarker.ReplaceAllString(body, ""))
}

func registerGitHubIssueSync(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/github/sync-issues",
		"sync-github-issues",
		h.syncGitHubIssues,
	)
	registerGitHubSyncStatus(api, h)
}

// syncGitHubIssues validates the request, then creates the Girdra cards in the
// background: the first synchronization of a repository creates hundreds of
// items and does not fit in an HTTP request.
func (h *Handler) syncGitHubIssues(
	ctx context.Context,
	in *githubIssueSyncInput,
) (*githubIssueSyncOutput, error) {
	owner, connection, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	repositories, mappings, statusMappings, err := h.githubIssueSyncPlan(connection, in.Body.Repository)
	if err != nil {
		return nil, err
	}

	run := h.startGitHubSync(
		ctx, connection.ID, githubSyncKindIssues, normalizeGitHubRepository(in.Body.Repository),
		func(background context.Context) (githubSyncReport, error) {
			report := githubSyncReport{}
			h.runGitHubIssueSync(background, owner, connection, token, repositories, mappings, statusMappings, &report)

			return report, nil
		},
	)

	view := githubSyncRunView(run)
	view.Created, view.Skipped = &view.IssuesCreated, &view.IssuesSkipped

	return &githubIssueSyncOutput{Body: view}, nil
}

// githubIssueSyncPlan resolves the repositories whose Issues become Girdra cards.
func (h *Handler) githubIssueSyncPlan(
	connection connector.Connector,
	requested string,
) ([]string, map[string]string, map[string]githubIssueStatusMapping, error) {
	if h.organization == nil || h.githubIssueLinks == nil {
		return nil, nil, nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubSyncUnavailable)
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil, nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubMappingInvalid)
	}

	statusMappings, err := decodeGitHubStatusMappings(connection.Config[githubRepositoryStatusMappingsConfigKey])
	if err != nil {
		return nil, nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubStatusMappingInvalid)
	}

	repositories := make([]string, 0)
	allowedRepositories := allowedGitHubRepositories(connection)

	if strings.TrimSpace(requested) != "" {
		repository := normalizeGitHubRepository(requested)
		if _, ok := allowedRepositories[repository]; !ok {
			return nil, nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
		}

		repositories = append(repositories, repository)
	} else {
		for repository := range allowedRepositories {
			repositories = append(repositories, repository)
		}

		sort.Strings(repositories)
	}

	if len(repositories) == 0 {
		return nil, nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubNoRepository)
	}

	return repositories, mappings, statusMappings, nil
}

// runGitHubIssueSync synchronizes each repository independently: a failing
// repository is reported and the others are still synchronized.
func (h *Handler) runGitHubIssueSync(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token string,
	repositories []string,
	mappings map[string]string,
	statusMappings map[string]githubIssueStatusMapping,
	report *githubSyncReport,
) {
	for _, repository := range repositories {
		if err := ctx.Err(); err != nil {
			report.fail(repository, message.GitHubSyncInterrupted.Wrap(err))

			return
		}

		statusMapping, hasStatusMapping := statusMappings[repository]
		if err := h.syncGitHubRepositoryIssues(
			ctx,
			owner,
			connection,
			token,
			repository,
			strings.TrimSpace(mappings[repository]),
			statusMapping,
			hasStatusMapping,
			report,
		); err != nil {
			report.fail(repository, err)
		}
	}
}

func (h *Handler) syncGitHubRepositoryIssues(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token, repository, listID string,
	statusMapping githubIssueStatusMapping,
	hasStatusMapping bool,
	report *githubSyncReport,
) error {
	mappedList, statusMapping, err := h.githubIssueTarget(
		ctx,
		owner,
		repository,
		listID,
		statusMapping,
		hasStatusMapping,
	)
	if err != nil {
		return err
	}

	parts := strings.SplitN(repository, "/", 2)

	issues, err := h.githubAPIClient().ListIssues(ctx, token, parts[0], parts[1])
	if err != nil {
		return githubCallFailure(message.GitHubIssuesUnreadable, err)
	}

	for _, issue := range issues {
		h.syncGitHubIssue(
			ctx,
			owner,
			connection,
			repository,
			mappedList,
			statusMapping,
			hasStatusMapping,
			issue,
			report,
		)
	}

	return nil
}

// githubIssueTarget resolves the Girdra list receiving the Issues of a
// repository and its validated status mapping; no list means only the cards
// already linked are updated.
func (h *Handler) githubIssueTarget(
	ctx context.Context,
	owner, repository, listID string,
	statusMapping githubIssueStatusMapping,
	hasStatusMapping bool,
) (*productivity.OrganizationList, githubIssueStatusMapping, error) {
	if listID == "" {
		return nil, statusMapping, nil
	}

	list, err := h.organization.GetList(ctx, owner, listID)
	if err != nil {
		return nil, statusMapping, message.GitHubListUnreadable.Wrap(err)
	}

	if list.ArchivedAt != nil {
		return nil, statusMapping, message.GitHubListArchived.New("list", list.Name)
	}

	statusMapping, err = normalizeAndValidateGitHubStatusMapping(list, statusMapping, hasStatusMapping)
	if err != nil {
		return nil, statusMapping, message.GitHubStatusesRefused.Wrap(err, "repository", repository)
	}

	return &list, statusMapping, nil
}

func (h *Handler) syncGitHubIssue(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	mappedList *productivity.OrganizationList,
	statusMapping githubIssueStatusMapping,
	hasStatusMapping bool,
	issue platformgithub.Issue,
	report *githubSyncReport,
) {
	if issue.PullRequest != nil {
		return
	}

	issue.Body = stripGirdraIssueMarker(issue.Body)

	unlock := h.lockGitHubIssue(owner, repository, issue.Number)
	defer unlock()

	link, err := h.githubIssueLinks.GetByIssue(ctx, owner, repository, issue.Number)
	if err == nil {
		if link.ConnectorID != connection.ID {
			report.IssuesSkipped++

			return
		}

		updated, updateErr := h.updateLinkedGitHubIssue(
			ctx, owner, mappedList, statusMapping, hasStatusMapping, link, issue,
		)
		switch {
		case updateErr != nil:
			report.fail(repository, message.GitHubIssueNotUpdated.Wrap(updateErr, "number", issue.Number))
		case updated:
			report.IssuesUpdated++
		default:
			report.IssuesSkipped++
		}

		return
	}

	if !errors.Is(err, github.ErrIssueLinkNotFound) {
		report.fail(repository, message.GitHubIssueNotUpdated.Wrap(err, "number", issue.Number))

		return
	}

	if mappedList == nil {
		report.IssuesSkipped++

		return
	}

	if err := h.createGitHubIssueCard(
		ctx,
		owner,
		connection,
		repository,
		*mappedList,
		statusMapping,
		issue,
	); err != nil {
		report.fail(repository, message.GitHubIssueNotSynced.Wrap(err, "number", issue.Number))

		return
	}

	report.IssuesCreated++
}

func (h *Handler) createGitHubIssueCard(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	list productivity.OrganizationList,
	statusMapping githubIssueStatusMapping,
	issue platformgithub.Issue,
) error {
	if strings.TrimSpace(list.SpaceID) == "" {
		return message.GitHubListNoSpace.New()
	}

	targetStatus, err := resolveGitHubIssueStatus(list, statusMapping, issue.State)
	if err != nil {
		return err
	}

	item, err := h.organization.CreateItem(ctx, owner, list.ID, productivity.Item{
		Type:        "task",
		Title:       issue.Title,
		Description: issue.Body,
		Status:      targetStatus,
	})
	if err != nil {
		return message.GitHubItemNotCreated.Wrap(err)
	}

	link, err := github.NewIssueLink(
		owner, list.SpaceID, item.ID, connection.ID, repository, issue.Number,
		issue.NodeID, issue.Title, issue.HTMLURL, issue.State, nowUTC(),
	)
	if err != nil {
		return err
	}

	applyGitHubIssueSource(&link, issue)

	if _, err := h.githubIssueLinks.Create(ctx, link); err != nil {
		return message.GitHubItemNotLinked.Wrap(err)
	}

	return nil
}

func (h *Handler) updateLinkedGitHubIssue(
	ctx context.Context,
	owner string,
	configuredList *productivity.OrganizationList,
	statusMapping githubIssueStatusMapping,
	hasStatusMapping bool,
	link github.IssueLink,
	issue platformgithub.Issue,
) (bool, error) {
	if issueSourceIsOlder(link.SourceUpdatedAt, issue.UpdatedAt) {
		return false, nil
	}

	item, err := h.organization.GetItem(ctx, owner, link.ItemID)
	if err != nil {
		return false, message.GitHubItemUnreadable.Wrap(err)
	}

	if item.ArchivedAt != nil {
		return false, message.GitHubItemArchived.New()
	}

	currentList, err := h.organization.GetList(ctx, owner, item.ListID)
	if err != nil || currentList.ArchivedAt != nil {
		return false, message.GitHubItemListUnavailable.New()
	}

	if configuredList == nil {
		configuredList = &currentList
	}

	statusMapping, err = normalizeAndValidateGitHubStatusMapping(
		*configuredList, statusMapping, hasStatusMapping,
	)
	if err != nil {
		return false, message.GitHubStatusesRefused.Wrap(err, "repository", link.Repository)
	}

	targetStatus, err := resolveGitHubIssueStatus(*configuredList, statusMapping, issue.State)
	if err != nil {
		return false, err
	}

	if item.ListID != configuredList.ID {
		statusName := targetStatus

		targetStatus = findStatusName(currentList, statusName)
		if targetStatus == "" {
			return false, message.GitHubItemStatusMissing.New("status", statusName)
		}
	}

	return h.applyLinkedGitHubIssue(ctx, owner, link, issue, targetStatus)
}

func findStatusName(list productivity.OrganizationList, name string) string {
	for _, status := range list.EffectiveStatuses() {
		if strings.EqualFold(status.Name, name) {
			return status.Name
		}
	}

	return ""
}

func (h *Handler) applyLinkedGitHubIssue(
	ctx context.Context,
	owner string,
	link github.IssueLink,
	issue platformgithub.Issue,
	targetStatus string,
) (bool, error) {
	savedLink, sourceChanged, err := h.githubIssueLinks.UpdateSource(
		ctx, link.Version, issueLinkSource(link, issue),
	)
	if err != nil {
		if errors.Is(err, github.ErrIssueLinkConflict) {
			return false, nil
		}

		return false, message.GitHubLinkNotUpdated.Wrap(err)
	}

	if issueSourceIsOlder(savedLink.SourceUpdatedAt, issue.UpdatedAt) {
		return false, nil
	}

	currentLink, err := h.githubIssueLinks.GetByIssue(
		ctx, savedLink.OwnerID, savedLink.Repository, savedLink.IssueNumber,
	)
	if err != nil {
		return false, message.GitHubLinkNotUpdated.Wrap(err)
	}

	if currentLink.Version != savedLink.Version || issueSourceIsOlder(currentLink.SourceUpdatedAt, issue.UpdatedAt) {
		return false, nil
	}

	item, err := h.organization.GetItem(ctx, owner, link.ItemID)
	if err != nil {
		return false, message.GitHubItemUnreadable.Wrap(err)
	}

	if item.Resource != nil {
		return sourceChanged, nil
	}

	statusAlreadyProjected := !sourceChanged && item.GitHubIssueSourceVersion >= savedLink.Version &&
		item.GitHubIssueProjectedStatus == targetStatus

	statusToPersist := targetStatus
	if statusAlreadyProjected {
		statusToPersist = item.Status
	}

	itemChanged := item.Title != issue.Title || item.Description != issue.Body ||
		(!statusAlreadyProjected && item.Status != targetStatus) ||
		item.GitHubIssueSourceVersion < savedLink.Version || item.GitHubIssueProjectedStatus != targetStatus
	if itemChanged {
		currentItem := item
		item.Title = issue.Title

		item.Description = issue.Body
		item.Status = statusToPersist

		item.GitHubIssueSourceVersion = savedLink.Version
		item.GitHubIssueProjectedStatus = targetStatus

		updatedItem, err := h.organization.UpdateItem(ctx, item)
		if err != nil {
			return false, message.GitHubItemNotUpdated.Wrap(err)
		}

		if currentItem.Status != updatedItem.Status {
			if _, err := h.applyStatusRecurrence(ctx, owner, currentItem, updatedItem); err != nil {
				return false, message.GitHubRecurrenceFailed.Wrap(err)
			}
		}
	}

	return itemChanged || sourceChanged, nil
}

func normalizeAndValidateGitHubStatusMapping(
	list productivity.OrganizationList,
	mapping githubIssueStatusMapping,
	hasMapping bool,
) (githubIssueStatusMapping, error) {
	if !hasMapping {
		mapping = defaultGitHubIssueStatusMapping(list)
	} else {
		mapping.Open = strings.TrimSpace(mapping.Open)

		mapping.Closed = strings.TrimSpace(mapping.Closed)
		if mapping.Open == "" || mapping.Closed == "" {
			return githubIssueStatusMapping{}, message.GitHubTargetStatusMissing.New()
		}
	}

	return mapping, validateGitHubIssueStatusMapping(list, mapping)
}

func issueSourceIsOlder(current, next time.Time) bool {
	return !current.IsZero() && (next.IsZero() || next.Before(current))
}

func issueLinkSource(link github.IssueLink, issue platformgithub.Issue) github.IssueLink {
	link.IssueNodeID = issue.NodeID
	link.IssueTitle = issue.Title
	link.IssueURL = issue.HTMLURL
	link.State = issue.State
	link.StateReason = issue.StateReason
	link.SourceCreatedAt = issue.CreatedAt.UTC()
	link.SourceUpdatedAt = issue.UpdatedAt.UTC()
	link.SourceClosedAt = cloneGitHubTime(issue.ClosedAt)
	link.Author = issue.Author.Login

	link.Assignees = make([]string, 0, len(issue.Assignees))
	for _, assignee := range issue.Assignees {
		link.Assignees = append(link.Assignees, assignee.Login)
	}

	link.Labels = make([]string, 0, len(issue.Labels))
	for _, label := range issue.Labels {
		link.Labels = append(link.Labels, label.Name)
	}

	if issue.Milestone != nil {
		link.Milestone = issue.Milestone.Title
	} else {
		link.Milestone = ""
	}

	return link
}

func applyGitHubIssueSource(link *github.IssueLink, issue platformgithub.Issue) {
	*link = issueLinkSource(*link, issue)
}

func cloneGitHubTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}

	copy := value.UTC()

	return &copy
}
