package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/productivity"
)

// Pull Requests name Girdra items by their public identifier (TASK-12); the
// association is read from the Pull Request projection, it is not copied.

type itemPublicIDInput struct {
	PublicID string `path:"publicId"`
}

type itemPullRequestDTO struct {
	Repository  string `json:"repository"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	State       string `json:"state"`
	Draft       bool   `json:"draft"`
	Merged      bool   `json:"merged"`
	Closing     bool   `json:"closing"`
	ReviewState string `json:"reviewState"`
	ChecksState string `json:"checksState"`
	UpdatedAt   string `json:"updatedAt"`
	MergedAt    string `json:"mergedAt,omitempty"`
}

type itemPullRequestsOutput struct {
	Body []itemPullRequestDTO
}

type itemPullRequestsBatchInput struct {
	Body struct {
		ListID    string   `json:"listId,omitempty"`
		PublicIDs []string `json:"publicIds"`
	}
}

type itemPullRequestsBatchResult struct {
	PublicID     string               `json:"publicId"`
	PullRequests []itemPullRequestDTO `json:"pullRequests"`
}

type itemPullRequestsBatchOutput struct {
	Body []itemPullRequestsBatchResult
}

const maxItemPullRequestBatchSize = 100

var girdraPublicIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$`)

func registerItemPullRequests(api huma.API, h *Handler) {
	reg(
		api, http.MethodGet, "/api/v1/items/by-public-id/{publicId}",
		"get-organization-item-by-public-id", h.getOrganizationItemByPublicID,
	)
	reg(
		api, http.MethodGet, "/api/v1/items/{id}/pull-requests",
		"list-organization-item-pull-requests", h.listOrganizationItemPullRequests,
	)
	reg(
		api, http.MethodPost, "/api/v1/items/pull-requests/batch",
		"list-organization-items-pull-requests", h.listOrganizationItemsPullRequests,
	)
}

func (h *Handler) getOrganizationItemByPublicID(
	ctx context.Context,
	in *itemPublicIDInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.GetItemByPublicID(ctx, owner, in.PublicID)
	if err != nil {
		return nil, problem(err)
	}

	value, scope, err := h.requireItemPermission(ctx, owner, value.ID, access.PermissionNone)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{presentItem(scope, value)}, nil
}

func (h *Handler) listOrganizationItemPullRequests(
	ctx context.Context,
	in *idInput,
) (*itemPullRequestsOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	item, err := h.organization.GetItem(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	list, err := h.organization.GetList(ctx, owner, item.ListID)
	if err != nil {
		return nil, problem(err)
	}

	result := []itemPullRequestDTO{}
	if h.githubPullRequests == nil || item.PublicID == "" {
		return &itemPullRequestsOutput{Body: result}, nil
	}

	values, err := h.githubPullRequests.List(
		ctx, owner, list.SpaceID, github.PullRequestFilter{Mentions: item.PublicID},
	)
	if err != nil {
		return nil, problem(err)
	}

	for _, value := range values {
		if value.WorkspaceID != list.SpaceID || !pullRequestCanBelongToItem(value, item) {
			continue
		}

		reference, ok := itemReference(value, item.PublicID)
		if !ok {
			continue
		}

		result = append(result, itemPullRequestDTOOf(value, reference))
	}

	return &itemPullRequestsOutput{Body: result}, nil
}

func (h *Handler) listOrganizationItemsPullRequests(
	ctx context.Context,
	in *itemPullRequestsBatchInput,
) (*itemPullRequestsBatchOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	listID := strings.TrimSpace(in.Body.ListID)

	publicIDs, requested, err := normalizeItemPullRequestPublicIDs(in.Body.PublicIDs)
	if err != nil {
		return nil, err
	}

	workspace, itemsByPublicID, workspaceByPublicID, err := h.resolveItemPullRequestBatchScope(
		ctx, owner, listID, publicIDs,
	)
	if err != nil {
		return nil, err
	}

	byPublicID := make(map[string][]itemPullRequestDTO, len(publicIDs))
	if h.githubPullRequests != nil {
		pulls, listErr := h.githubPullRequests.List(
			ctx,
			owner,
			workspace,
			github.PullRequestFilter{MentionsAny: publicIDs},
		)
		if listErr != nil {
			return nil, problem(listErr)
		}

		seen := make(map[string]struct{})
		for _, pull := range pulls {
			appendPullRequestReferences(
				byPublicID, seen, pull, requested, itemsByPublicID, workspaceByPublicID,
			)
		}
	}

	return &itemPullRequestsBatchOutput{Body: itemPullRequestBatchResults(publicIDs, byPublicID)}, nil
}

func normalizeItemPullRequestPublicIDs(
	values []string,
) ([]string, map[string]struct{}, error) {
	if len(values) == 0 || len(values) > maxItemPullRequestBatchSize {
		return nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubItemIDsInvalid)
	}

	publicIDs := make([]string, 0, len(values))

	requested := make(map[string]struct{}, len(values))
	for _, value := range values {
		publicID := strings.ToUpper(strings.TrimSpace(value))
		if !girdraPublicIDPattern.MatchString(publicID) {
			return nil, nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubItemIDsInvalid)
		}

		if _, exists := requested[publicID]; exists {
			continue
		}

		requested[publicID] = struct{}{}
		publicIDs = append(publicIDs, publicID)
	}

	return publicIDs, requested, nil
}

func (h *Handler) resolveItemPullRequestBatchScope(
	ctx context.Context,
	owner, listID string,
	publicIDs []string,
) (string, map[string]productivity.Item, map[string]string, error) {
	itemsByPublicID := make(map[string]productivity.Item, len(publicIDs))
	workspaceByPublicID := make(map[string]string, len(publicIDs))

	if listID != "" {
		list, err := h.organization.GetList(ctx, owner, listID)
		if err != nil {
			return "", nil, nil, problem(err)
		}

		items, err := h.organization.ListItems(ctx, owner, listID, productivity.OrganizationFilter{})
		if err != nil {
			return "", nil, nil, problem(err)
		}

		itemsByPublicID = activeItemsByPublicID(items)
		for publicID := range itemsByPublicID {
			workspaceByPublicID[publicID] = list.SpaceID
		}

		return list.SpaceID, itemsByPublicID, workspaceByPublicID, nil
	}

	for _, publicID := range publicIDs {
		item, err := h.organization.GetItemByPublicID(ctx, owner, publicID)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}

		if err != nil {
			return "", nil, nil, problem(err)
		}

		if item.ArchivedAt != nil {
			continue
		}

		list, err := h.organization.GetList(ctx, owner, item.ListID)
		if err != nil {
			return "", nil, nil, problem(err)
		}

		itemsByPublicID[publicID] = item
		workspaceByPublicID[publicID] = list.SpaceID
	}

	return "", itemsByPublicID, workspaceByPublicID, nil
}

func activeItemsByPublicID(items []productivity.Item) map[string]productivity.Item {
	result := make(map[string]productivity.Item, len(items))
	for _, item := range items {
		if item.PublicID != "" && item.ArchivedAt == nil {
			result[strings.ToUpper(item.PublicID)] = item
		}
	}

	return result
}

func appendPullRequestReferences(
	results map[string][]itemPullRequestDTO,
	seen map[string]struct{},
	value github.PullRequest,
	requested map[string]struct{},
	items map[string]productivity.Item,
	workspaces map[string]string,
) {
	for _, reference := range github.ItemReferences(value.Title, value.Body) {
		publicID := strings.ToUpper(strings.TrimSpace(reference.PublicID))
		if _, ok := requested[publicID]; !ok {
			continue
		}

		item, exists := items[publicID]
		if !exists ||
			value.WorkspaceID != workspaces[publicID] ||
			!pullRequestCanBelongToItem(value, item) {
			continue
		}

		key := fmt.Sprintf("%s:%s#%d", publicID, value.Repository, value.Number)
		if _, duplicate := seen[key]; duplicate {
			continue
		}

		seen[key] = struct{}{}

		results[publicID] = append(results[publicID], itemPullRequestDTOOf(value, reference))
	}
}

func itemPullRequestBatchResults(
	publicIDs []string,
	pullRequestsByPublicID map[string][]itemPullRequestDTO,
) []itemPullRequestsBatchResult {
	result := make([]itemPullRequestsBatchResult, 0, len(publicIDs))
	for _, publicID := range publicIDs {
		pullRequests := pullRequestsByPublicID[publicID]
		if pullRequests == nil {
			pullRequests = []itemPullRequestDTO{}
		}

		result = append(result, itemPullRequestsBatchResult{PublicID: publicID, PullRequests: pullRequests})
	}

	return result
}

// A Girdra public identifier can be reused by isolated environments sharing a
// GitHub repository. A merged PR must have merged after the item was created;
// other PRs must have changed after it existed before being treated as a reference.
func pullRequestCanBelongToItem(value github.PullRequest, item productivity.Item) bool {
	if item.CreatedAt.IsZero() {
		return true
	}

	if value.Merged {
		return value.MergedAt != nil && !value.MergedAt.Before(item.CreatedAt)
	}

	if value.ClosedAt != nil && value.ClosedAt.Before(item.CreatedAt) {
		return false
	}

	return !value.UpdatedAt.Before(item.CreatedAt)
}

func itemReference(value github.PullRequest, publicID string) (github.ItemReference, bool) {
	for _, reference := range github.ItemReferences(value.Title, value.Body) {
		if strings.EqualFold(reference.PublicID, publicID) {
			return reference, true
		}
	}

	return github.ItemReference{}, false
}

func itemPullRequestDTOOf(value github.PullRequest, reference github.ItemReference) itemPullRequestDTO {
	return itemPullRequestDTO{
		Repository: value.Repository, Number: value.Number, Title: value.Title,
		URL: value.URL, State: value.State, Draft: value.Draft, Merged: value.Merged,
		Closing: reference.Closing, ReviewState: value.ReviewState, ChecksState: value.ChecksState,
		UpdatedAt: value.UpdatedAt.UTC().Format(time.RFC3339), MergedAt: githubTime(value.MergedAt),
	}
}

// closeMergedPullRequestItems applies the legacy fallback on the merged
// `pull_request:closed` event unless a workflow rule owns the mapping.
func (h *Handler) closeMergedPullRequestItems(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	value github.PullRequest,
	closedEvent bool,
) error {
	if h.organization == nil || !closedEvent || !value.Merged {
		return nil
	}

	var failures []error

	if err := h.applyMergeStatusRules(ctx, owner, connection, repository, value); err != nil {
		failures = append(failures, err)
	}

	for _, reference := range github.ItemReferences(value.Title, value.Body) {
		if !reference.Closing {
			continue
		}

		if err := h.closeReferencedItem(ctx, owner, connection, repository, reference.PublicID, value); err != nil {
			failures = append(failures, fmt.Errorf("%s (PR #%d): %w", reference.PublicID, value.Number, err))
		}
	}

	return errors.Join(failures...)
}

func (h *Handler) closeReferencedItem(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository, publicID string,
	value github.PullRequest,
) error {
	item, err := h.organization.GetItemByPublicID(ctx, owner, publicID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	if item.ArchivedAt != nil || item.Resource != nil {
		return nil
	}

	rules, err := decodeGitHubWorkflowStatusMappings(connection.Config[githubRepositoryWorkflowStatusMappingsConfigKey])
	if err != nil {
		// A malformed configured ruleset is not permission to use the legacy
		// transition. Keep the item unchanged until the configuration is fixed.
		return nil
	}

	listMappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil
	}

	if listMappings[repository] == item.ListID && len(rules[repository]) > 0 {
		return nil
	}

	list, err := h.organization.GetList(ctx, owner, item.ListID)
	if err != nil {
		return err
	}

	statuses := list.EffectiveStatuses()
	if productivity.IsFinalStatus(statuses, item.Status) {
		return nil
	}

	target, err := pullRequestClosingStatus(list)
	if err != nil {
		return err
	}

	if target.Name == "" || item.Status == target.Name {
		return nil
	}

	current := item

	if target.Group.IsFinal() {
		completedAt := time.Now().UTC()
		if value.MergedAt != nil {
			completedAt = value.MergedAt.UTC()
		}

		item.CompletedAt = &completedAt
	} else {
		item.CompletedAt = nil
	}

	item.Status = target.Name

	updated, err := h.organization.UpdateItem(ctx, item)
	if err != nil {
		return err
	}

	_, err = h.applyStatusRecurrence(ctx, owner, current, updated)

	return err
}

func pullRequestClosingStatus(list productivity.OrganizationList) (productivity.ListStatus, error) {
	statuses := list.EffectiveStatuses()
	if list.PullRequestClosingStatusID == "" {
		for _, group := range []productivity.StatusGroup{productivity.StatusDone, productivity.StatusClosed} {
			for _, status := range statuses {
				if status.Group == group {
					return status, nil
				}
			}
		}

		return productivity.ListStatus{}, nil
	}

	for _, status := range statuses {
		if status.ID == list.PullRequestClosingStatusID {
			return status, nil
		}
	}

	return productivity.ListStatus{}, message.ClosingStatusMissing.As(domain.ErrInvalid)
}
