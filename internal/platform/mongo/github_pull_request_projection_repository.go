package mongo

import (
	"context"
	"regexp"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type GitHubPullRequestProjectionRepository struct {
	collection *mongo.Collection
}

func NewGitHubPullRequestProjectionRepository(db *Database) *GitHubPullRequestProjectionRepository {
	return &GitHubPullRequestProjectionRepository{
		collection: db.DB.Collection("github_pull_requests"),
	}
}

type githubPullRequestProjectionDocument struct {
	ID             string     `bson:"id"`
	OwnerID        string     `bson:"owner_id"`
	WorkspaceID    string     `bson:"workspace_id"`
	ConnectorID    string     `bson:"connector_id"`
	Repository     string     `bson:"repository"`
	Number         int        `bson:"number"`
	NodeID         string     `bson:"node_id"`
	Title          string     `bson:"title"`
	Body           string     `bson:"body"`
	URL            string     `bson:"url"`
	State          string     `bson:"state"`
	Draft          bool       `bson:"draft"`
	Merged         bool       `bson:"merged"`
	Author         string     `bson:"author"`
	BaseRef        string     `bson:"base_ref"`
	HeadRef        string     `bson:"head_ref"`
	HeadSHA        string     `bson:"head_sha"`
	MergeCommitSHA string     `bson:"merge_commit_sha,omitempty"`
	ReviewState    string     `bson:"review_state"`
	ChecksState    string     `bson:"checks_state"`
	CreatedAt      time.Time  `bson:"created_at"`
	UpdatedAt      time.Time  `bson:"updated_at"`
	ClosedAt       *time.Time `bson:"closed_at,omitempty"`
	MergedAt       *time.Time `bson:"merged_at,omitempty"`
	SyncedAt       time.Time  `bson:"synced_at"`
}

func githubPullRequestProjectionDocumentFromDomain(
	value github.PullRequest,
) githubPullRequestProjectionDocument {
	return githubPullRequestProjectionDocument{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID,
		ConnectorID: value.ConnectorID, Repository: value.Repository, Number: value.Number,
		NodeID: value.NodeID, Title: value.Title, Body: value.Body, URL: value.URL,
		State: value.State, Draft: value.Draft, Merged: value.Merged, Author: value.Author,
		BaseRef: value.BaseRef, HeadRef: value.HeadRef, HeadSHA: value.HeadSHA,
		MergeCommitSHA: value.MergeCommitSHA,
		ReviewState:    value.ReviewState, ChecksState: value.ChecksState,
		CreatedAt: value.CreatedAt.UTC(), UpdatedAt: value.UpdatedAt.UTC(),
		ClosedAt: cloneTime(value.ClosedAt), MergedAt: cloneTime(value.MergedAt),
		SyncedAt: value.SyncedAt.UTC(),
	}
}

func (d githubPullRequestProjectionDocument) domain() github.PullRequest {
	return github.PullRequest{
		ID: d.ID, OwnerID: d.OwnerID, WorkspaceID: d.WorkspaceID,
		ConnectorID: d.ConnectorID, Repository: d.Repository, Number: d.Number,
		NodeID: d.NodeID, Title: d.Title, Body: d.Body, URL: d.URL,
		State: d.State, Draft: d.Draft, Merged: d.Merged, Author: d.Author,
		BaseRef: d.BaseRef, HeadRef: d.HeadRef, HeadSHA: d.HeadSHA,
		MergeCommitSHA: d.MergeCommitSHA,
		ReviewState:    d.ReviewState, ChecksState: d.ChecksState,
		CreatedAt: d.CreatedAt.UTC(), UpdatedAt: d.UpdatedAt.UTC(),
		ClosedAt: cloneTime(d.ClosedAt), MergedAt: cloneTime(d.MergedAt),
		SyncedAt: d.SyncedAt.UTC(),
	}
}

func (r *GitHubPullRequestProjectionRepository) List(
	ctx context.Context,
	owner, workspace string,
	filter github.PullRequestFilter,
) ([]github.PullRequest, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	query := bson.M{"owner_id": owner}
	if workspace != "" || (filter.Mentions == "" && len(filter.MentionsAny) == 0) {
		query["workspace_id"] = workspace
	}

	mentions := append([]string(nil), filter.MentionsAny...)
	if filter.Mentions != "" {
		mentions = append(mentions, filter.Mentions)
	}

	if len(mentions) != 0 {
		// Candidates only: the caller confirms each reference with its parser.
		quoted := make([]string, 0, len(mentions))
		for _, mention := range mentions {
			quoted = append(quoted, regexp.QuoteMeta(mention))
		}

		pattern := bson.Regex{Pattern: "(?:" + strings.Join(quoted, "|") + ")", Options: "i"}
		query["$or"] = bson.A{bson.M{"title": pattern}, bson.M{"body": pattern}}
	}

	if filter.Repository != "" {
		query["repository"] = filter.Repository
	}

	if filter.State != "" {
		query["state"] = filter.State
	}

	if filter.Author != "" {
		query["author"] = filter.Author
	}

	if filter.ReviewState != "" {
		query["review_state"] = filter.ReviewState
	}

	if filter.ChecksState != "" {
		query["checks_state"] = filter.ChecksState
	}

	cursor, err := r.collection.Find(ctx, query, options.Find().SetSort(bson.D{
		{Key: "updated_at", Value: -1},
		{Key: "repository", Value: 1},
		{Key: "number", Value: -1},
	}))
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubPullRequestProjectionDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.PullRequest, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubPullRequestProjectionRepository) Upsert(
	ctx context.Context,
	value github.PullRequest,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := value.Validate(); err != nil {
		return err
	}

	_, err := r.collection.ReplaceOne(
		ctx,
		bson.M{
			"owner_id":     value.OwnerID,
			"workspace_id": value.WorkspaceID,
			"repository":   value.Repository,
			"number":       value.Number,
		},
		githubPullRequestProjectionDocumentFromDomain(value),
		options.Replace().SetUpsert(true),
	)

	return mapError(err)
}

func githubPullRequestProjectionIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "repository", Value: 1},
				{Key: "number", Value: 1},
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

var _ github.PullRequestRepository = (*GitHubPullRequestProjectionRepository)(nil)
