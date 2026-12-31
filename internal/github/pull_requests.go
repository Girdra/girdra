package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

type PullRequestLink struct {
	ID                string
	OwnerID           string
	WorkspaceID       string
	ConnectorID       string
	Repository        string
	PullRequestNumber int
	PullRequestNodeID string
	PullRequestTitle  string
	PullRequestURL    string
	State             string
	Merged            bool
	IssueLinkID       string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type PullRequestLinkRepository interface {
	List(context.Context, string, string) ([]PullRequestLink, error)
	ListByPullRequest(context.Context, string, string, string, int) ([]PullRequestLink, error)
	Create(context.Context, PullRequestLink) error
}

type PullRequestLinkService struct{ repository PullRequestLinkRepository }

var (
	ErrPullRequestLinkInvalid  = errors.New("invalid GitHub pull request link")
	ErrPullRequestLinkConflict = errors.New("GitHub pull request link conflict")
)

func NewPullRequestLinkService(repository PullRequestLinkRepository) *PullRequestLinkService {
	return &PullRequestLinkService{repository: repository}
}

func NewPullRequestLink(
	owner, workspace, connectorID, repository string,
	number int,
	nodeID, title, issueURL, state string,
	merged bool,
	issueLinkID string,
	now time.Time,
) PullRequestLink {
	return PullRequestLink{
		ID:                uuid.NewV7().String(),
		OwnerID:           strings.TrimSpace(owner),
		WorkspaceID:       strings.TrimSpace(workspace),
		ConnectorID:       strings.TrimSpace(connectorID),
		Repository:        strings.TrimSpace(repository),
		PullRequestNumber: number,
		PullRequestNodeID: strings.TrimSpace(nodeID),
		PullRequestTitle:  strings.TrimSpace(title),
		PullRequestURL:    strings.TrimSpace(issueURL),
		State:             strings.TrimSpace(state),
		Merged:            merged,
		IssueLinkID:       strings.TrimSpace(issueLinkID),
		CreatedAt:         now.UTC(),
		UpdatedAt:         now.UTC(),
	}
}

func (l PullRequestLink) Validate() error {
	for name, value := range map[string]string{
		"owner":         l.OwnerID,
		"connector":     l.ConnectorID,
		repositoryField: l.Repository,
		"pull request":  l.PullRequestNodeID,
		"issue link":    l.IssueLinkID,
	} {
		if value == "" {
			return fmt.Errorf("%s is required", name)
		}
	}

	if l.PullRequestNumber < 1 || l.CreatedAt.IsZero() || l.UpdatedAt.IsZero() {
		return errors.New("pull request link metadata is invalid")
	}

	return nil
}

func (s *PullRequestLinkService) List(
	ctx context.Context,
	owner, workspace string,
) ([]PullRequestLink, error) {
	return s.repository.List(ctx, owner, workspace)
}

func (s *PullRequestLinkService) ListByPullRequest(
	ctx context.Context,
	owner, workspace, repository string,
	number int,
) ([]PullRequestLink, error) {
	return s.repository.ListByPullRequest(ctx, owner, workspace, repository, number)
}

func (s *PullRequestLinkService) Create(
	ctx context.Context,
	value PullRequestLink,
) error {
	if err := value.Validate(); err != nil {
		return errors.Join(ErrPullRequestLinkInvalid, err)
	}

	return s.repository.Create(ctx, value)
}
