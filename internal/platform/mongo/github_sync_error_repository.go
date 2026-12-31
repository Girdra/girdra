package mongo

import (
	"context"
	"time"

	"girdra.dev/girdra/internal/github"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type GitHubSyncErrorRepository struct{ collection *mongo.Collection }

func NewGitHubSyncErrorRepository(db *Database) *GitHubSyncErrorRepository {
	return &GitHubSyncErrorRepository{collection: db.DB.Collection("github_sync_errors")}
}

type githubSyncErrorDocument struct {
	ID          string    `bson:"id"`
	OwnerID     string    `bson:"owner_id"`
	ConnectorID string    `bson:"connector_id"`
	Repository  string    `bson:"repository,omitempty"`
	Message     string    `bson:"message"`
	OccurredAt  time.Time `bson:"occurred_at"`
}

func (r *GitHubSyncErrorRepository) Save(ctx context.Context, value github.SyncError) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := value.Validate(); err != nil {
		return err
	}

	_, err := r.collection.InsertOne(ctx, githubSyncErrorDocument{
		ID: value.ID, OwnerID: value.OwnerID, ConnectorID: value.ConnectorID,
		Repository: value.Repository, Message: value.Message, OccurredAt: value.OccurredAt.UTC(),
	})

	return mapError(err)
}

func (r *GitHubSyncErrorRepository) List(
	ctx context.Context,
	owner, connectorID string,
) ([]github.SyncError, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx,
		bson.M{"owner_id": owner, "connector_id": connectorID},
		options.Find().SetSort(bson.D{{Key: "occurred_at", Value: -1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubSyncErrorDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.SyncError, 0, len(documents))
	for _, document := range documents {
		values = append(values, github.SyncError{
			ID: document.ID, OwnerID: document.OwnerID, ConnectorID: document.ConnectorID,
			Repository: document.Repository, Message: document.Message,
			OccurredAt: document.OccurredAt.UTC(),
		})
	}

	return values, nil
}

func githubSyncErrorIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "connector_id", Value: 1}, {Key: "occurred_at", Value: -1}}},
	}
}

var _ github.SyncErrorRepository = (*GitHubSyncErrorRepository)(nil)
