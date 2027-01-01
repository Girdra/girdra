package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/push"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type pushSubscriptionDTO struct {
	ID             string     `bson:"id"`
	UserID         string     `bson:"user_id"`
	Channel        string     `bson:"channel"`
	Endpoint       string     `bson:"endpoint"`
	P256DH         string     `bson:"p256dh"`
	Auth           string     `bson:"auth"`
	ExpirationTime *time.Time `bson:"expiration_time,omitempty"`
	UserAgent      string     `bson:"user_agent,omitempty"`
	CreatedAt      time.Time  `bson:"created_at"`
	LastSeenAt     time.Time  `bson:"last_seen_at"`
	RevokedAt      *time.Time `bson:"revoked_at,omitempty"`
}

type PushSubscriptionRepository struct{ collection *mongo.Collection }

func NewPushSubscriptionRepository(db *Database) *PushSubscriptionRepository {
	return &PushSubscriptionRepository{
		collection: db.DB.Collection("notification_subscriptions"),
	}
}

func (r *PushSubscriptionRepository) Upsert(
	ctx context.Context,
	value push.Subscription,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	dto := pushSubscriptionDTO{
		ID:             value.ID,
		UserID:         value.UserID,
		Channel:        value.Channel,
		Endpoint:       value.Endpoint,
		P256DH:         value.P256DH,
		Auth:           value.Auth,
		ExpirationTime: value.ExpirationTime,
		UserAgent:      value.UserAgent,
		CreatedAt:      value.CreatedAt.UTC(),
		LastSeenAt:     value.LastSeenAt.UTC(),
	}
	update := bson.M{
		"$set": bson.M{
			"user_id":         dto.UserID,
			"channel":         dto.Channel,
			"endpoint":        dto.Endpoint,
			"p256dh":          dto.P256DH,
			"auth":            dto.Auth,
			"expiration_time": dto.ExpirationTime,
			"user_agent":      dto.UserAgent,
			"last_seen_at":    dto.LastSeenAt,
			"revoked_at":      nil,
		},
		"$setOnInsert": bson.M{"id": dto.ID, "created_at": dto.CreatedAt},
	}
	_, err := r.collection.UpdateOne(
		ctx,
		bson.M{
			"user_id":  value.UserID,
			"channel":  value.Channel,
			"endpoint": value.Endpoint,
		},
		update,
		options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}

func (r *PushSubscriptionRepository) List(
	ctx context.Context,
	userID string,
) ([]push.Subscription, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(
		ctx,
		bson.M{"user_id": userID, "revoked_at": nil},
		options.Find().SetSort(bson.D{{Key: "last_seen_at", Value: -1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	values := make([]push.Subscription, 0)

	for cursor.Next(ctx) {
		var dto pushSubscriptionDTO
		if err := cursor.Decode(&dto); err != nil {
			return nil, err
		}

		values = append(
			values,
			push.Subscription{
				ID:             dto.ID,
				UserID:         dto.UserID,
				Channel:        dto.Channel,
				Endpoint:       dto.Endpoint,
				P256DH:         dto.P256DH,
				Auth:           dto.Auth,
				ExpirationTime: dto.ExpirationTime,
				UserAgent:      dto.UserAgent,
				CreatedAt:      dto.CreatedAt.UTC(),
				LastSeenAt:     dto.LastSeenAt.UTC(),
				RevokedAt:      dto.RevokedAt,
			},
		)
	}

	return values, cursor.Err()
}

func (r *PushSubscriptionRepository) Revoke(
	ctx context.Context,
	userID, id string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "user_id": userID, "revoked_at": nil},
		bson.M{"$set": bson.M{"revoked_at": now.UTC()}},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrNotFound
	}

	return nil
}
