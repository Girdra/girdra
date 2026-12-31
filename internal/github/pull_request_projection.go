package github

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"
)

// PullRequest is the read model projected from GitHub. It is deliberately
// independent from PullRequestLink: a PR remains visible even when it has no
// Girdra Issue relation.
type PullRequest struct {
	ID             string
	OwnerID        string
	WorkspaceID    string
	ConnectorID    string
	Repository     string
	Number         int
	NodeID         string
	Title          string
	Body           string
	URL            string
	State          string
	Draft          bool
	Merged         bool
	Author         string
	BaseRef        string
	HeadRef        string
	HeadSHA        string
	MergeCommitSHA string
	ReviewState    string
	ChecksState    string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ClosedAt       *time.Time
	MergedAt       *time.Time
	SyncedAt       time.Time
}

type PullRequestFilter struct {
	Repository  string
	State       string
	Author      string
	ReviewState string
	ChecksState string
	// Mentions keeps the Pull Requests whose title or body names this Girdra
	// identifier (TASK-12). With it, an empty workspace reads every workspace.
	Mentions string
	// MentionsAny matches the title or body against any of these Girdra identifiers.
	MentionsAny []string
}

type PullRequestRepository interface {
	List(context.Context, string, string, PullRequestFilter) ([]PullRequest, error)
	Upsert(context.Context, PullRequest) error
}

var ErrPullRequestNotFound = errors.New("GitHub pull request not found")

func NewPullRequest(
	owner, workspace, connectorID, repository string,
	number int,
	now time.Time,
) PullRequest {
	return PullRequest{
		ID:          uuid.NewV7().String(),
		OwnerID:     strings.TrimSpace(owner),
		WorkspaceID: strings.TrimSpace(workspace),
		ConnectorID: strings.TrimSpace(connectorID),
		Repository:  strings.TrimSpace(repository),
		Number:      number,
		CreatedAt:   now.UTC(),
		UpdatedAt:   now.UTC(),
		SyncedAt:    now.UTC(),
	}
}

func (p PullRequest) Validate() error {
	if strings.TrimSpace(p.OwnerID) == "" ||
		strings.TrimSpace(p.WorkspaceID) == "" ||
		strings.TrimSpace(p.ConnectorID) == "" ||
		strings.TrimSpace(p.Repository) == "" ||
		p.Number < 1 ||
		strings.TrimSpace(p.NodeID) == "" ||
		strings.TrimSpace(p.Title) == "" ||
		strings.TrimSpace(p.URL) == "" ||
		p.CreatedAt.IsZero() ||
		p.UpdatedAt.IsZero() ||
		p.SyncedAt.IsZero() {
		return errors.New("GitHub pull request projection is incomplete")
	}

	return nil
}
