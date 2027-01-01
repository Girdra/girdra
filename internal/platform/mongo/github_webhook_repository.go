package mongo

import (
	"context"
	"errors"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
)

type GitHubWebhookRepository struct {
	collection *mongo.Collection
}

func NewGitHubWebhookRepository(db *Database) *GitHubWebhookRepository {
	return &GitHubWebhookRepository{
		collection: db.DB.Collection("github_webhook_events"),
	}
}

type githubWebhookEventDocument struct {
	OwnerID        string                    `bson:"owner_id,omitempty"`
	DeliveryID     string                    `bson:"delivery_id"`
	Event          string                    `bson:"event"`
	InstallationID string                    `bson:"installation_id,omitempty"`
	Repository     string                    `bson:"repository,omitempty"`
	ConnectorIDs   []string                  `bson:"connector_ids,omitempty"`
	Payload        []byte                    `bson:"payload"`
	Status         github.WebhookEventStatus `bson:"status"`
	Attempts       int                       `bson:"attempts"`
	LastError      string                    `bson:"last_error,omitempty"`
	LastDetail     *message.Detail           `bson:"last_error_detail,omitempty"`
	LockedUntil    *time.Time                `bson:"locked_until,omitempty"`
	ReceivedAt     time.Time                 `bson:"received_at"`
	ProcessedAt    *time.Time                `bson:"processed_at,omitempty"`
}

func (r *GitHubWebhookRepository) SaveIfAbsent(
	ctx context.Context,
	value github.WebhookEvent,
) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := value.Validate(); err != nil {
		return false, err
	}

	_, err := r.collection.InsertOne(ctx, githubWebhookEventDocumentFromDomain(value))
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}

	return true, mapError(err)
}

func githubWebhookEventDocumentFromDomain(value github.WebhookEvent) githubWebhookEventDocument {
	return githubWebhookEventDocument{
		OwnerID:        value.OwnerID,
		DeliveryID:     value.DeliveryID,
		Event:          value.Event,
		InstallationID: value.InstallationID,
		Repository:     value.Repository,
		ConnectorIDs:   append([]string(nil), value.ConnectorIDs...),
		Payload:        append([]byte(nil), value.Payload...),
		Status:         value.Status,
		Attempts:       value.Attempts,
		LastError:      value.LastError.Message,
		LastDetail:     codedDetail(value.LastError),
		LockedUntil:    cloneTime(value.LockedUntil),
		ReceivedAt:     value.ReceivedAt.UTC(),
		ProcessedAt:    cloneTime(value.ProcessedAt),
	}
}

func (r *GitHubWebhookRepository) ClaimPending(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
) (github.WebhookEvent, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document githubWebhookEventDocument

	err := r.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"status": github.WebhookPending,
			"$or": []bson.M{
				{"locked_until": bson.M{"$exists": false}},
				{"locked_until": bson.M{"$lte": now.UTC()}},
			},
		},
		bson.M{
			"$set": bson.M{
				"status":       github.WebhookProcessing,
				"locked_until": now.UTC().Add(lease),
			},
			"$inc": bson.M{"attempts": 1},
		},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "received_at", Value: 1}}).
			SetReturnDocument(options.After),
	).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return github.WebhookEvent{}, domain.ErrNotFound
	}

	if err != nil {
		return github.WebhookEvent{}, mapError(err)
	}

	return githubWebhookEventFromDocument(document), nil
}

func (r *GitHubWebhookRepository) MarkProcessed(
	ctx context.Context,
	deliveryID string,
	at time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(ctx, bson.M{"delivery_id": deliveryID}, bson.M{
		"$set": bson.M{
			"status":       github.WebhookProcessed,
			"processed_at": at.UTC(),
			"last_error":   "",
			"locked_until": nil,
		},
	})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return github.ErrWebhookEventNotFound
	}

	return nil
}

func (r *GitHubWebhookRepository) MarkFailed(
	ctx context.Context,
	deliveryID string,
	detail message.Detail,
	nextAttempt time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(ctx, bson.M{"delivery_id": deliveryID}, bson.M{
		"$set": bson.M{
			"status":     github.WebhookPending,
			"last_error": detail.Message, "last_error_detail": codedDetail(detail),
			"locked_until": nextAttempt.UTC(),
		},
	})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return github.ErrWebhookEventNotFound
	}

	return nil
}

func (r *GitHubWebhookRepository) MarkPermanentlyFailed(
	ctx context.Context,
	deliveryID string,
	detail message.Detail,
	at time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(ctx, bson.M{"delivery_id": deliveryID}, bson.M{
		"$set": bson.M{
			"status":     github.WebhookFailed,
			"last_error": detail.Message, "last_error_detail": codedDetail(detail),
			"processed_at": at.UTC(),
			"locked_until": nil,
		},
	})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return github.ErrWebhookEventNotFound
	}

	return nil
}

func (r *GitHubWebhookRepository) List(
	ctx context.Context,
	connectorID, status string,
) ([]github.WebhookEvent, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := bson.M{}
	if connectorID != "" {
		filter["connector_ids"] = connectorID
	}

	if status != "" {
		filter["status"] = status
	}

	cursor, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "received_at", Value: -1}}))
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubWebhookEventDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.WebhookEvent, 0, len(documents))
	for _, document := range documents {
		values = append(values, githubWebhookEventFromDocument(document))
	}

	return values, nil
}

func (r *GitHubWebhookRepository) ListRecent(
	ctx context.Context,
	connectorID, eventName string,
	repository string,
	limit int64,
) ([]github.WebhookEvent, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if limit < 1 {
		return []github.WebhookEvent{}, nil
	}

	cursor, err := r.collection.Find(ctx,
		bson.M{
			"connector_ids": connectorID,
			"event":         eventName,
			"repository":    bson.M{"$regex": "^" + regexp.QuoteMeta(repository) + "$", "$options": "i"},
		},
		options.Find().SetSort(bson.D{{Key: "received_at", Value: -1}}).SetLimit(limit),
	)
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubWebhookEventDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.WebhookEvent, 0, len(documents))
	for _, document := range documents {
		values = append(values, githubWebhookEventFromDocument(document))
	}

	return values, nil
}

// repositoryCollation compares repository names like GitHub does, without case:
// a delivery carries the display name, a connector the normalized one.
func repositoryCollation() *options.Collation {
	return &options.Collation{Locale: "en", Strength: 2}
}

// LatestByRepository runs one indexed read per repository: the cost does not
// grow with the number of recorded deliveries.
func (r *GitHubWebhookRepository) LatestByRepository(
	ctx context.Context,
	owner, connectorID string,
	repositories []string,
) (map[string]github.WebhookEvent, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result := make(map[string]github.WebhookEvent, len(repositories))
	for _, repository := range repositories {
		var document githubWebhookEventDocument

		err := r.collection.FindOne(ctx,
			bson.M{
				"connector_ids": connectorID,
				"repository":    repository,
				// Like the journal, deliveries recorded without an owner are kept.
				"owner_id": bson.M{"$in": bson.A{owner, "", nil}},
			},
			options.FindOne().
				SetSort(bson.D{{Key: "received_at", Value: -1}}).
				SetProjection(bson.M{"payload": 0}).
				SetCollation(repositoryCollation()),
		).Decode(&document)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}

		if err != nil {
			return nil, mapError(err)
		}

		result[repository] = githubWebhookEventFromDocument(document)
	}

	return result, nil
}

func githubWebhookEventFromDocument(document githubWebhookEventDocument) github.WebhookEvent {
	return github.WebhookEvent{
		OwnerID:        document.OwnerID,
		DeliveryID:     document.DeliveryID,
		Event:          document.Event,
		InstallationID: document.InstallationID,
		Repository:     document.Repository,
		ConnectorIDs:   append([]string(nil), document.ConnectorIDs...),
		Payload:        append([]byte(nil), document.Payload...),
		Status:         document.Status,
		Attempts:       document.Attempts,
		LastError:      storedDetail(document.LastError, document.LastDetail),
		LockedUntil:    cloneTime(document.LockedUntil),
		ReceivedAt:     document.ReceivedAt.UTC(),
		ProcessedAt:    cloneTime(document.ProcessedAt),
	}
}

var (
	_ github.ProcessingEventRepository = (*GitHubWebhookRepository)(nil)
	_ github.LatestEventRepository     = (*GitHubWebhookRepository)(nil)
)
