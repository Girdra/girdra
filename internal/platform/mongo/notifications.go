package mongo

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/notification"
)

type notificationDTO struct {
	ID            string            `bson:"id"`
	UserID        string            `bson:"user_id"`
	Type          string            `bson:"type"`
	Severity      string            `bson:"severity"`
	Title         string            `bson:"title"`
	Body          string            `bson:"body"`
	Route         string            `bson:"route,omitempty"`
	Payload       map[string]string `bson:"payload,omitempty"`
	SourceEventID string            `bson:"source_event_id,omitempty"`
	CreatedAt     time.Time         `bson:"created_at"`
	ReadAt        *time.Time        `bson:"read_at,omitempty"`
	ArchivedAt    *time.Time        `bson:"archived_at,omitempty"`
	SnoozedUntil  *time.Time        `bson:"snoozed_until,omitempty"`
	Priority      string            `bson:"priority,omitempty"`
	WorkspaceID   string            `bson:"workspace_id,omitempty"`
	ItemID        string            `bson:"item_id,omitempty"`
	Context       map[string]string `bson:"context,omitempty"`
	Category      string            `bson:"category,omitempty"`
	Code          string            `bson:"code,omitempty"`
	Params        map[string]string `bson:"params,omitempty"`
}

type inboxPreferencesDTO struct {
	UserID        string   `bson:"user_id"`
	WorkspaceID   string   `bson:"workspace_id"`
	Version       int64    `bson:"version"`
	PrimaryEvents []string `bson:"primary_events"`
	Sort          string   `bson:"sort"`
	GroupBy       string   `bson:"group_by"`
	ShowAll       bool     `bson:"show_all"`
	OpenMode      string   `bson:"open_mode"`
}

type NotificationRepository struct {
	collection  *mongo.Collection
	preferences *mongo.Collection
}

func inboxPreferencesIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "workspace_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

func NewNotificationRepository(db *Database) *NotificationRepository {
	return &NotificationRepository{
		collection:  db.DB.Collection("notifications"),
		preferences: db.DB.Collection("inbox_preferences"),
	}
}

func preferencesDTO(value notification.UserPreferences) inboxPreferencesDTO {
	return inboxPreferencesDTO{
		UserID: value.UserID, WorkspaceID: value.WorkspaceID, Version: value.Version,
		PrimaryEvents: value.PrimaryEvents, Sort: value.Sort, GroupBy: value.GroupBy,
		ShowAll: value.ShowAll, OpenMode: value.OpenMode,
	}
}

func fromPreferencesDTO(value inboxPreferencesDTO) notification.UserPreferences {
	return notification.UserPreferences{
		UserID: value.UserID, WorkspaceID: value.WorkspaceID, Version: value.Version,
		PrimaryEvents: value.PrimaryEvents, Sort: value.Sort, GroupBy: value.GroupBy,
		ShowAll: value.ShowAll, OpenMode: value.OpenMode,
	}
}

func toNotificationDTO(value notification.Notification) notificationDTO {
	return notificationDTO{
		ID:            value.ID,
		UserID:        value.UserID,
		Type:          value.Type,
		Severity:      string(value.Severity),
		Title:         value.Title,
		Body:          value.Body,
		Route:         value.Route,
		Payload:       value.Payload,
		SourceEventID: value.SourceEventID,
		CreatedAt:     value.CreatedAt.UTC(),
		ReadAt:        value.ReadAt,
		ArchivedAt:    value.ArchivedAt,
		SnoozedUntil:  value.SnoozedUntil,
		Priority:      value.Priority,
		WorkspaceID:   value.WorkspaceID,
		ItemID:        value.ItemID,
		Context:       value.Context,
		Category:      value.Category,
		Code:          value.Code,
		Params:        value.Params,
	}
}

func fromNotificationDTO(value notificationDTO) notification.Notification {
	return notification.Notification{
		ID:            value.ID,
		UserID:        value.UserID,
		Type:          value.Type,
		Severity:      notification.Severity(value.Severity),
		Title:         value.Title,
		Body:          value.Body,
		Route:         value.Route,
		Payload:       value.Payload,
		SourceEventID: value.SourceEventID,
		CreatedAt:     value.CreatedAt.UTC(),
		ReadAt:        value.ReadAt,
		ArchivedAt:    value.ArchivedAt,
		SnoozedUntil:  value.SnoozedUntil,
		Priority:      value.Priority,
		WorkspaceID:   value.WorkspaceID,
		ItemID:        value.ItemID,
		Context:       value.Context,
		Category:      value.Category,
		Code:          value.Code,
		Params:        value.Params,
	}
}

func (r *NotificationRepository) Create(
	ctx context.Context,
	value notification.Notification,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, toNotificationDTO(value))

	return mapError(err)
}

func (r *NotificationRepository) CreateIfAbsent(
	ctx context.Context,
	value notification.Notification,
) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, toNotificationDTO(value))
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}

	if err != nil {
		return false, mapError(err)
	}

	return true, nil
}

func (r *NotificationRepository) GetPreferences(
	ctx context.Context,
	userID, workspaceID string,
) (notification.UserPreferences, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	key := bson.M{"user_id": userID, "workspace_id": workspaceID}

	var value inboxPreferencesDTO

	err := r.preferences.FindOne(ctx, key).Decode(&value)
	if err == nil {
		return fromPreferencesDTO(value), nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return notification.UserPreferences{}, mapError(err)
	}

	defaults := preferencesDTO(notification.DefaultPreferences(userID, workspaceID))
	if _, err = r.preferences.InsertOne(ctx, defaults); err != nil && !mongo.IsDuplicateKeyError(err) {
		return notification.UserPreferences{}, mapError(err)
	}

	if err = r.preferences.FindOne(ctx, key).Decode(&value); err != nil {
		return notification.UserPreferences{}, mapError(err)
	}

	return fromPreferencesDTO(value), nil
}

func (r *NotificationRepository) UpdatePreferences(
	ctx context.Context,
	value notification.UserPreferences,
	expectedVersion int64,
) (notification.UserPreferences, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := bson.M{
		"user_id": value.UserID, "workspace_id": value.WorkspaceID, "version": expectedVersion,
	}
	update := bson.M{
		"$set": bson.M{
			"primary_events": value.PrimaryEvents, "sort": value.Sort, "group_by": value.GroupBy,
			"show_all": value.ShowAll, "open_mode": value.OpenMode,
		},
		"$inc": bson.M{"version": 1},
	}

	var updated inboxPreferencesDTO

	err := r.preferences.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).
		Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return notification.UserPreferences{}, domain.ErrConflict
	}

	if err != nil {
		return notification.UserPreferences{}, mapError(err)
	}

	return fromPreferencesDTO(updated), nil
}

func (r *NotificationRepository) List(
	ctx context.Context,
	userID string,
	filter notification.Filter,
) ([]notification.Notification, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	query := bson.M{"user_id": userID}
	if filter.WorkspaceID != "" {
		query["workspace_id"] = filter.WorkspaceID
	}

	if filter.ArchivedOnly {
		query["archived_at"] = bson.M{"$ne": nil}
	} else if !filter.IncludeArchived {
		query["archived_at"] = nil
	}

	if filter.UnreadOnly {
		query["read_at"] = nil
	}

	if filter.Category != "" {
		switch filter.Category {
		case "later":
			query["snoozed_until"] = bson.M{"$gt": filter.Now.UTC()}
		case "all", "cleared":
			// The tab is a view scope, not a stored event category.
		case "primary":
			query["$or"] = bson.A{
				bson.M{"category": "primary"},
				bson.M{"category": bson.M{"$exists": false}},
				bson.M{"category": ""},
			}
		default:
			query["category"] = filter.Category
		}
	}

	cursor, err := r.collection.Find(
		ctx,
		query,
		options.Find().
			SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetLimit(100),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	values := make([]notification.Notification, 0)

	for cursor.Next(ctx) {
		var value notificationDTO
		if err := cursor.Decode(&value); err != nil {
			return nil, err
		}

		values = append(values, fromNotificationDTO(value))
	}

	if err := cursor.Err(); err != nil {
		return nil, err
	}

	return values, nil
}

func (r *NotificationRepository) MarkRead(
	ctx context.Context,
	userID, id string,
	now time.Time,
) error {
	return r.updateOwned(
		ctx,
		userID,
		id,
		bson.M{"$set": bson.M{"read_at": now.UTC()}},
	)
}

func (r *NotificationRepository) MarkAllRead(
	ctx context.Context,
	userID string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.UpdateMany(
		ctx,
		bson.M{"user_id": userID, "archived_at": nil, "read_at": nil},
		bson.M{"$set": bson.M{"read_at": now.UTC()}},
	)

	return mapError(err)
}

func (r *NotificationRepository) Archive(
	ctx context.Context,
	userID, id string,
	now time.Time,
) error {
	return r.updateOwned(
		ctx,
		userID,
		id,
		bson.M{"$set": bson.M{"archived_at": now.UTC()}},
	)
}

func (r *NotificationRepository) Restore(ctx context.Context, userID, id string) error {
	return r.updateOwned(ctx, userID, id, bson.M{"$unset": bson.M{"archived_at": ""}})
}

func (r *NotificationRepository) Snooze(ctx context.Context, userID, id string, until time.Time) error {
	return r.updateOwned(ctx, userID, id, bson.M{"$set": bson.M{"snoozed_until": until.UTC()}})
}

func (r *NotificationRepository) SetRead(ctx context.Context, userID, id string, read bool, now time.Time) error {
	if read {
		return r.updateOwned(ctx, userID, id, bson.M{"$set": bson.M{"read_at": now.UTC()}})
	}

	return r.updateOwned(ctx, userID, id, bson.M{"$unset": bson.M{"read_at": ""}})
}

func (r *NotificationRepository) updateOwned(
	ctx context.Context,
	userID, id string,
	update bson.M,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "user_id": userID},
		update,
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrNotFound
	}

	return nil
}
