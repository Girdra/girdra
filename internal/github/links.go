package github

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"
)

type IssueLink struct {
	ID              string
	OwnerID         string
	WorkspaceID     string
	ItemID          string
	ConnectorID     string
	Repository      string
	IssueNumber     int
	IssueNodeID     string
	IssueTitle      string
	IssueURL        string
	State           string
	StateReason     string
	SourceCreatedAt time.Time
	SourceUpdatedAt time.Time
	SourceClosedAt  *time.Time
	Author          string
	Assignees       []string
	Labels          []string
	Milestone       string
	Version         uint64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type IssueLinkRepository interface {
	List(context.Context, string, string) ([]IssueLink, error)
	GetByItem(context.Context, string, string) (IssueLink, error)
	GetByIssue(context.Context, string, string, int) (IssueLink, error)
	Create(context.Context, IssueLink) error
	Update(context.Context, IssueLink, uint64) error
}

type IssueLinkByIDRepository interface {
	GetByID(context.Context, string, string) (IssueLink, error)
}

type IssueLinkService struct{ repository IssueLinkRepository }

// UpdateSource replaces only the GitHub-owned snapshot for an existing link.
// The Girdra item identity and the link's audit creation time remain unchanged.
func (s *IssueLinkService) UpdateSource(
	ctx context.Context,
	expectedVersion uint64,
	value IssueLink,
) (IssueLink, bool, error) {
	current, err := s.repository.GetByIssue(ctx, value.OwnerID, value.Repository, value.IssueNumber)
	if err != nil {
		return IssueLink{}, false, err
	}

	if current.Version != expectedVersion {
		return current, false, ErrIssueLinkConflict
	}

	if issueSourceIsOlder(current.SourceUpdatedAt, value.SourceUpdatedAt) || sameGitHubIssueSource(current, value) {
		return current, false, nil
	}

	current.ConnectorID = value.ConnectorID
	current.IssueNodeID = value.IssueNodeID
	current.IssueTitle = value.IssueTitle
	current.IssueURL = value.IssueURL
	current.State = value.State
	current.StateReason = value.StateReason
	current.SourceCreatedAt = value.SourceCreatedAt
	current.SourceUpdatedAt = value.SourceUpdatedAt
	current.SourceClosedAt = cloneIssueTime(value.SourceClosedAt)
	current.Author = value.Author
	current.Assignees = append([]string(nil), value.Assignees...)
	current.Labels = append([]string(nil), value.Labels...)
	current.Milestone = value.Milestone
	current.Version++
	current.UpdatedAt = time.Now().UTC()

	if err := current.Validate(); err != nil {
		return IssueLink{}, false, errors.Join(ErrIssueLinkInvalid, err)
	}

	if err := s.repository.Update(ctx, current, expectedVersion); err != nil {
		return IssueLink{}, false, err
	}

	return current, true, nil
}

// issueSourceIsOlder protects stored source data from delayed pages, webhook
// retries, or overlapping sync runs that return an earlier snapshot.
func issueSourceIsOlder(current, next time.Time) bool {
	return !current.IsZero() && (next.IsZero() || next.Before(current))
}

func sameGitHubIssueSource(current, next IssueLink) bool {
	return current.ConnectorID == next.ConnectorID &&
		current.IssueNodeID == next.IssueNodeID &&
		current.IssueTitle == next.IssueTitle &&
		current.IssueURL == next.IssueURL &&
		current.State == next.State &&
		current.StateReason == next.StateReason &&
		current.SourceCreatedAt.Equal(next.SourceCreatedAt) &&
		current.SourceUpdatedAt.Equal(next.SourceUpdatedAt) &&
		sameIssueTime(current.SourceClosedAt, next.SourceClosedAt) &&
		current.Author == next.Author &&
		slices.Equal(current.Assignees, next.Assignees) &&
		slices.Equal(current.Labels, next.Labels) &&
		current.Milestone == next.Milestone
}

func sameIssueTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	return left.Equal(*right)
}

func cloneIssueTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}

	copy := value.UTC()

	return &copy
}

var (
	ErrIssueLinkNotFound = errors.New("GitHub issue link not found")
	ErrIssueLinkConflict = errors.New("GitHub issue link conflict")
	ErrIssueLinkInvalid  = errors.New("invalid GitHub issue link")
)

func NewIssueLinkService(repository IssueLinkRepository) *IssueLinkService {
	return &IssueLinkService{repository: repository}
}

func NewIssueLink(
	owner, workspace, item, connectorID, repository string,
	number int,
	nodeID, title, issueURL, state string,
	now time.Time,
) (IssueLink, error) {
	value := IssueLink{
		ID:          uuid.NewV7().String(),
		OwnerID:     strings.TrimSpace(owner),
		WorkspaceID: strings.TrimSpace(workspace),
		ItemID:      strings.TrimSpace(item),
		ConnectorID: strings.TrimSpace(connectorID),
		Repository:  strings.TrimSpace(repository),
		IssueNumber: number,
		IssueNodeID: strings.TrimSpace(nodeID),
		IssueTitle:  strings.TrimSpace(title),
		IssueURL:    strings.TrimSpace(issueURL),
		State:       strings.TrimSpace(state),
		Version:     1,
		CreatedAt:   now.UTC(),
		UpdatedAt:   now.UTC(),
	}
	if err := value.Validate(); err != nil {
		return IssueLink{}, errors.Join(ErrIssueLinkInvalid, err)
	}

	return value, nil
}

func (l IssueLink) Validate() error {
	for name, value := range map[string]string{
		"owner":         l.OwnerID,
		"workspace":     l.WorkspaceID,
		"item":          l.ItemID,
		"connector":     l.ConnectorID,
		repositoryField: l.Repository,
		"issue node id": l.IssueNodeID,
		"issue title":   l.IssueTitle,
		"issue url":     l.IssueURL,
		"state":         l.State,
	} {
		if value == "" {
			return fmt.Errorf("%s is required", name)
		}
	}

	if l.IssueNumber < 1 || l.Version == 0 || l.CreatedAt.IsZero() || l.UpdatedAt.IsZero() {
		return errors.New("issue link metadata is invalid")
	}

	return nil
}

func (s *IssueLinkService) List(ctx context.Context, owner, workspace string) ([]IssueLink, error) {
	return s.repository.List(ctx, owner, workspace)
}

func (s *IssueLinkService) GetByIssue(
	ctx context.Context,
	owner, repository string,
	number int,
) (IssueLink, error) {
	return s.repository.GetByIssue(ctx, owner, repository, number)
}

func (s *IssueLinkService) GetByID(ctx context.Context, owner, id string) (IssueLink, error) {
	repository, ok := s.repository.(IssueLinkByIDRepository)
	if !ok {
		return IssueLink{}, ErrIssueLinkNotFound
	}

	return repository.GetByID(ctx, owner, id)
}

func (s *IssueLinkService) Create(ctx context.Context, value IssueLink) (IssueLink, error) {
	if _, err := s.repository.GetByItem(ctx, value.OwnerID, value.ItemID); err == nil {
		return IssueLink{}, ErrIssueLinkConflict
	} else if !errors.Is(err, ErrIssueLinkNotFound) {
		return IssueLink{}, err
	}

	value.UpdatedAt = time.Now().UTC()
	if err := value.Validate(); err != nil {
		return IssueLink{}, errors.Join(ErrIssueLinkInvalid, err)
	}

	if err := s.repository.Create(ctx, value); err != nil {
		return IssueLink{}, err
	}

	return value, nil
}
