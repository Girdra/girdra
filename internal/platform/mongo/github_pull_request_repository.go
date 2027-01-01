package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type GitHubPullRequestLinkRepository struct {
	collection *mongo.Collection
}

func NewGitHubPullRequestLinkRepository(db *Database) *GitHubPullRequestLinkRepository {
	return &GitHubPullRequestLinkRepository{
		collection: db.DB.Collection("github_pull_request_links"),
	}
}

type githubPullRequestLinkDocument struct {
	ID                string    `bson:"id"`
	OwnerID           string    `bson:"owner_id"`
	WorkspaceID       string    `bson:"workspace_id,omitempty"`
	ConnectorID       string    `bson:"connector_id"`
	Repository        string    `bson:"repository"`
	PullRequestNumber int       `bson:"pull_request_number"`
	PullRequestNodeID string    `bson:"pull_request_node_id"`
	PullRequestTitle  string    `bson:"pull_request_title"`
	PullRequestURL    string    `bson:"pull_request_url"`
	State             string    `bson:"state"`
	Merged            bool      `bson:"merged"`
	IssueLinkID       string    `bson:"issue_link_id"`
	CreatedAt         time.Time `bson:"created_at"`
	UpdatedAt         time.Time `bson:"updated_at"`
}

func (d githubPullRequestLinkDocument) domain() github.PullRequestLink {
	return github.PullRequestLink{
		ID:                d.ID,
		OwnerID:           d.OwnerID,
		WorkspaceID:       d.WorkspaceID,
		ConnectorID:       d.ConnectorID,
		Repository:        d.Repository,
		PullRequestNumber: d.PullRequestNumber,
		PullRequestNodeID: d.PullRequestNodeID,
		PullRequestTitle:  d.PullRequestTitle,
		PullRequestURL:    d.PullRequestURL,
		State:             d.State,
		Merged:            d.Merged,
		IssueLinkID:       d.IssueLinkID,
		CreatedAt:         d.CreatedAt.UTC(),
		UpdatedAt:         d.UpdatedAt.UTC(),
	}
}

func githubPullRequestLinkDocumentFromDomain(
	value github.PullRequestLink,
) githubPullRequestLinkDocument {
	return githubPullRequestLinkDocument{
		ID:                value.ID,
		OwnerID:           value.OwnerID,
		WorkspaceID:       value.WorkspaceID,
		ConnectorID:       value.ConnectorID,
		Repository:        value.Repository,
		PullRequestNumber: value.PullRequestNumber,
		PullRequestNodeID: value.PullRequestNodeID,
		PullRequestTitle:  value.PullRequestTitle,
		PullRequestURL:    value.PullRequestURL,
		State:             value.State,
		Merged:            value.Merged,
		IssueLinkID:       value.IssueLinkID,
		CreatedAt:         value.CreatedAt.UTC(),
		UpdatedAt:         value.UpdatedAt.UTC(),
	}
}

func (r *GitHubPullRequestLinkRepository) List(
	ctx context.Context,
	owner, workspace string,
) ([]github.PullRequestLink, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"owner_id":     owner,
		"workspace_id": workspace,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubPullRequestLinkDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.PullRequestLink, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubPullRequestLinkRepository) ListByPullRequest(
	ctx context.Context,
	owner, workspace, repository string,
	number int,
) ([]github.PullRequestLink, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"owner_id": owner, "workspace_id": workspace,
		"repository": repository, "pull_request_number": number,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubPullRequestLinkDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.PullRequestLink, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubPullRequestLinkRepository) Create(
	ctx context.Context,
	value github.PullRequestLink,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, githubPullRequestLinkDocumentFromDomain(value))

	return mapError(err)
}

func githubPullRequestLinkIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "repository", Value: 1},
				{Key: "pull_request_number", Value: 1},
				{Key: "issue_link_id", Value: 1},
			},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "updated_at", Value: -1},
			},
		},
	}
}

var _ github.PullRequestLinkRepository = (*GitHubPullRequestLinkRepository)(nil)
