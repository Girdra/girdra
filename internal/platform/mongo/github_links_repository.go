package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type GitHubIssueLinkRepository struct {
	collection *mongo.Collection
}

func NewGitHubIssueLinkRepository(db *Database) *GitHubIssueLinkRepository {
	return &GitHubIssueLinkRepository{
		collection: db.DB.Collection("github_issue_links"),
	}
}

type githubIssueLinkDocument struct {
	ID              string     `bson:"id"`
	OwnerID         string     `bson:"owner_id"`
	WorkspaceID     string     `bson:"workspace_id"`
	ItemID          string     `bson:"item_id"`
	ConnectorID     string     `bson:"connector_id"`
	Repository      string     `bson:"repository"`
	IssueNumber     int        `bson:"issue_number"`
	IssueNodeID     string     `bson:"issue_node_id"`
	IssueTitle      string     `bson:"issue_title"`
	IssueURL        string     `bson:"issue_url"`
	State           string     `bson:"state"`
	StateReason     string     `bson:"state_reason,omitempty"`
	SourceCreatedAt time.Time  `bson:"source_created_at,omitempty"`
	SourceUpdatedAt time.Time  `bson:"source_updated_at,omitempty"`
	SourceClosedAt  *time.Time `bson:"source_closed_at,omitempty"`
	Author          string     `bson:"author,omitempty"`
	Assignees       []string   `bson:"assignees,omitempty"`
	Labels          []string   `bson:"labels,omitempty"`
	Milestone       string     `bson:"milestone,omitempty"`
	Version         uint64     `bson:"version"`
	CreatedAt       time.Time  `bson:"created_at"`
	UpdatedAt       time.Time  `bson:"updated_at"`
}

func (d githubIssueLinkDocument) domain() github.IssueLink {
	return github.IssueLink{
		ID:              d.ID,
		OwnerID:         d.OwnerID,
		WorkspaceID:     d.WorkspaceID,
		ItemID:          d.ItemID,
		ConnectorID:     d.ConnectorID,
		Repository:      d.Repository,
		IssueNumber:     d.IssueNumber,
		IssueNodeID:     d.IssueNodeID,
		IssueTitle:      d.IssueTitle,
		IssueURL:        d.IssueURL,
		State:           d.State,
		StateReason:     d.StateReason,
		SourceCreatedAt: d.SourceCreatedAt.UTC(),
		SourceUpdatedAt: d.SourceUpdatedAt.UTC(),
		SourceClosedAt:  cloneTime(d.SourceClosedAt),
		Author:          d.Author,
		Assignees:       append([]string(nil), d.Assignees...),
		Labels:          append([]string(nil), d.Labels...),
		Milestone:       d.Milestone,
		Version:         d.Version,
		CreatedAt:       d.CreatedAt.UTC(),
		UpdatedAt:       d.UpdatedAt.UTC(),
	}
}

func githubIssueLinkDocumentFromDomain(value github.IssueLink) githubIssueLinkDocument {
	return githubIssueLinkDocument{
		ID:              value.ID,
		OwnerID:         value.OwnerID,
		WorkspaceID:     value.WorkspaceID,
		ItemID:          value.ItemID,
		ConnectorID:     value.ConnectorID,
		Repository:      value.Repository,
		IssueNumber:     value.IssueNumber,
		IssueNodeID:     value.IssueNodeID,
		IssueTitle:      value.IssueTitle,
		IssueURL:        value.IssueURL,
		State:           value.State,
		StateReason:     value.StateReason,
		SourceCreatedAt: value.SourceCreatedAt.UTC(),
		SourceUpdatedAt: value.SourceUpdatedAt.UTC(),
		SourceClosedAt:  cloneTime(value.SourceClosedAt),
		Author:          value.Author,
		Assignees:       append([]string(nil), value.Assignees...),
		Labels:          append([]string(nil), value.Labels...),
		Milestone:       value.Milestone,
		Version:         value.Version,
		CreatedAt:       value.CreatedAt.UTC(),
		UpdatedAt:       value.UpdatedAt.UTC(),
	}
}

func (r *GitHubIssueLinkRepository) List(
	ctx context.Context,
	owner, workspace string,
) ([]github.IssueLink, error) {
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

	var documents []githubIssueLinkDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.IssueLink, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubIssueLinkRepository) GetByItem(
	ctx context.Context,
	owner, item string,
) (github.IssueLink, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document githubIssueLinkDocument
	if err := r.collection.FindOne(ctx, bson.M{
		"owner_id": owner,
		"item_id":  item,
	}).Decode(&document); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return github.IssueLink{}, github.ErrIssueLinkNotFound
		}

		return github.IssueLink{}, mapError(err)
	}

	return document.domain(), nil
}

func (r *GitHubIssueLinkRepository) GetByID(
	ctx context.Context,
	owner, id string,
) (github.IssueLink, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document githubIssueLinkDocument
	if err := r.collection.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&document); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return github.IssueLink{}, github.ErrIssueLinkNotFound
		}

		return github.IssueLink{}, mapError(err)
	}

	return document.domain(), nil
}

func (r *GitHubIssueLinkRepository) GetByIssue(
	ctx context.Context,
	owner, repository string,
	number int,
) (github.IssueLink, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document githubIssueLinkDocument
	if err := r.collection.FindOne(ctx, bson.M{
		"owner_id":     owner,
		"repository":   repository,
		"issue_number": number,
	}).Decode(&document); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return github.IssueLink{}, github.ErrIssueLinkNotFound
		}

		return github.IssueLink{}, mapError(err)
	}

	return document.domain(), nil
}

func (r *GitHubIssueLinkRepository) Create(ctx context.Context, value github.IssueLink) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, githubIssueLinkDocumentFromDomain(value))

	return mapError(err)
}

func (r *GitHubIssueLinkRepository) Update(
	ctx context.Context,
	value github.IssueLink,
	expectedVersion uint64,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.ReplaceOne(
		ctx,
		githubIssueLinkCASFilter(value.OwnerID, value.ID, expectedVersion),
		githubIssueLinkDocumentFromDomain(value),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return github.ErrIssueLinkConflict
	}

	return nil
}

func githubIssueLinkCASFilter(ownerID, id string, expectedVersion uint64) bson.M {
	return bson.M{"owner_id": ownerID, "id": id, "version": expectedVersion}
}

var _ github.IssueLinkRepository = (*GitHubIssueLinkRepository)(nil)

func githubIssueLinkIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "item_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "repository", Value: 1},
				{Key: "issue_number", Value: 1},
			},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "workspace_id", Value: 1}, {Key: "updated_at", Value: -1}},
		},
	}
}
