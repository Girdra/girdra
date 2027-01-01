package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const calendarFeedsCollection = "calendar_feeds"

// calendarFeedDTO stores only the hash of the subscription token: the clear
// token cannot be read back from the database.
type calendarFeedDTO struct {
	UserID         string     `bson:"user_id"`
	Version        int64      `bson:"version"`
	ListIDs        []string   `bson:"list_ids"`
	AllDayReminder string     `bson:"all_day_reminder"`
	TimedReminder  string     `bson:"timed_reminder"`
	TokenHash      string     `bson:"token_hash,omitempty"`
	TokenHint      string     `bson:"token_hint,omitempty"`
	TokenCreatedAt *time.Time `bson:"token_created_at,omitempty"`
}

type CalendarFeedRepository struct {
	collection *mongo.Collection
}

func calendarFeedIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{
			Keys: bson.D{{Key: "token_hash", Value: 1}},
			Options: options.Index().SetUnique(true).SetPartialFilterExpression(
				bson.M{"token_hash": bson.M{"$type": "string"}},
			),
		},
	}
}

func NewCalendarFeedRepository(db *Database) *CalendarFeedRepository {
	return &CalendarFeedRepository{collection: db.DB.Collection(calendarFeedsCollection)}
}

func calendarFeedToDTO(value calendar.Feed) calendarFeedDTO {
	listIDs := value.ListIDs
	if listIDs == nil {
		listIDs = []string{}
	}

	return calendarFeedDTO{
		UserID: value.UserID, Version: value.Version, ListIDs: listIDs,
		AllDayReminder: string(value.AllDayReminder), TimedReminder: string(value.TimedReminder),
		TokenHash: value.TokenHash, TokenHint: value.TokenHint, TokenCreatedAt: value.TokenCreatedAt,
	}
}

func calendarFeedFromDTO(value calendarFeedDTO) calendar.Feed {
	listIDs := value.ListIDs
	if listIDs == nil {
		listIDs = []string{}
	}

	return calendar.Feed{
		UserID: value.UserID, Version: value.Version, ListIDs: listIDs,
		AllDayReminder: calendar.AllDayReminder(value.AllDayReminder),
		TimedReminder:  calendar.TimedReminder(value.TimedReminder),
		TokenHash:      value.TokenHash, TokenHint: value.TokenHint, TokenCreatedAt: value.TokenCreatedAt,
	}
}

func (r *CalendarFeedRepository) GetFeed(ctx context.Context, userID string) (calendar.Feed, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	value, err := findOrInsertUserDocument(
		ctx, r.collection, userID, calendarFeedToDTO(calendar.DefaultFeed(userID)),
	)
	if err != nil {
		return calendar.Feed{}, err
	}

	return calendarFeedFromDTO(value), nil
}

func (r *CalendarFeedRepository) UpdateFeed(
	ctx context.Context,
	value calendar.Feed,
	expectedVersion int64,
) (calendar.Feed, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	dto := calendarFeedToDTO(value)
	set := bson.M{
		"list_ids": dto.ListIDs, "all_day_reminder": dto.AllDayReminder, "timed_reminder": dto.TimedReminder,
	}
	update := bson.M{"$set": set, "$inc": bson.M{"version": 1}}

	if dto.TokenHash != "" {
		set["token_hash"] = dto.TokenHash
		set["token_hint"] = dto.TokenHint
		set["token_created_at"] = dto.TokenCreatedAt
	} else {
		update["$unset"] = bson.M{"token_hash": "", "token_hint": "", "token_created_at": ""}
	}

	var updated calendarFeedDTO

	err := r.collection.FindOneAndUpdate(
		ctx,
		bson.M{"user_id": value.UserID, "version": expectedVersion},
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return calendar.Feed{}, domain.ErrConflict
	}

	if err != nil {
		return calendar.Feed{}, mapError(err)
	}

	return calendarFeedFromDTO(updated), nil
}

func (r *CalendarFeedRepository) FindFeedByTokenHash(ctx context.Context, tokenHash string) (calendar.Feed, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if tokenHash == "" {
		return calendar.Feed{}, domain.ErrNotFound
	}

	var value calendarFeedDTO

	err := r.collection.FindOne(ctx, bson.M{"token_hash": tokenHash}).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return calendar.Feed{}, domain.ErrNotFound
	}

	if err != nil {
		return calendar.Feed{}, mapError(err)
	}

	return calendarFeedFromDTO(value), nil
}
