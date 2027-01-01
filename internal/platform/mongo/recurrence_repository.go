package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type (
	RecurrenceRuleRepository       struct{ collection *mongo.Collection }
	RecurrenceOccurrenceRepository struct{ collection *mongo.Collection }
)

// recurrenceRuleDTO preserves the historical driver-default lowercase BSON
// keys. They intentionally differ from the snake_case occurrence document.
type recurrenceRuleDTO struct {
	ID             string               `bson:"id"`
	OwnerID        string               `bson:"ownerid"`
	WorkspaceID    string               `bson:"workspaceid"`
	Target         recurrence.Target    `bson:"target"`
	TargetID       string               `bson:"targetid"`
	ItemID         string               `bson:"itemid"`
	ListID         string               `bson:"listid"`
	Title          string               `bson:"title"`
	Body           string               `bson:"body"`
	Route          string               `bson:"route"`
	Timezone       string               `bson:"timezone"`
	Strategy       recurrence.Strategy  `bson:"strategy"`
	NextStatus     string               `bson:"nextstatus"`
	TriggerStatus  string               `bson:"triggerstatus,omitempty"`
	Frequency      recurrence.Frequency `bson:"frequency"`
	Interval       int                  `bson:"interval"`
	Weekdays       []time.Weekday       `bson:"weekdays"`
	DayOfMonth     int                  `bson:"dayofmonth"`
	Position       *recurrence.Position `bson:"position"`
	Month          time.Month           `bson:"month"`
	CalendarDates  []time.Time          `bson:"calendardates"`
	StartAt        time.Time            `bson:"startat"`
	EndAt          *time.Time           `bson:"endat"`
	MaxCount       int                  `bson:"maxcount"`
	Paused         bool                 `bson:"paused"`
	Version        uint64               `bson:"version"`
	ArchivedAt     *time.Time           `bson:"archivedat"`
	CreatedAt      time.Time            `bson:"createdat"`
	UpdatedAt      time.Time            `bson:"updatedat"`
	IdempotencyKey string               `bson:"idempotencykey,omitempty"`
}

func recurrenceRuleDocument(value recurrence.Rule) recurrenceRuleDTO {
	return recurrenceRuleDTO{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID,
		Target: value.Target, TargetID: value.TargetID, ItemID: value.ItemID,
		ListID: value.ListID, Title: value.Title, Body: value.Body, Route: value.Route,
		Timezone: value.Timezone, Strategy: value.Strategy, NextStatus: value.NextStatus,
		TriggerStatus: value.TriggerStatus,
		Frequency:     value.Frequency, Interval: value.Interval, Weekdays: value.Weekdays,
		DayOfMonth: value.DayOfMonth, Position: value.Position, Month: value.Month,
		CalendarDates: value.CalendarDates, StartAt: value.StartAt.UTC(), EndAt: value.EndAt,
		MaxCount: value.MaxCount, Paused: value.Paused, Version: value.Version,
		ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt.UTC(),
		UpdatedAt: value.UpdatedAt.UTC(), IdempotencyKey: value.IdempotencyKey,
	}
}

func (value recurrenceRuleDTO) rule() recurrence.Rule {
	return recurrence.Rule{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID,
		Target: value.Target, TargetID: value.TargetID, ItemID: value.ItemID,
		ListID: value.ListID, Title: value.Title, Body: value.Body, Route: value.Route,
		Timezone: value.Timezone, Strategy: value.Strategy, NextStatus: value.NextStatus,
		TriggerStatus: value.TriggerStatus,
		Frequency:     value.Frequency, Interval: value.Interval, Weekdays: value.Weekdays,
		DayOfMonth: value.DayOfMonth, Position: value.Position, Month: value.Month,
		CalendarDates: value.CalendarDates, StartAt: value.StartAt.UTC(), EndAt: value.EndAt,
		MaxCount: value.MaxCount, Paused: value.Paused, Version: value.Version,
		ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt.UTC(),
		UpdatedAt: value.UpdatedAt.UTC(), IdempotencyKey: value.IdempotencyKey,
	}
}

func NewRecurrenceRuleRepository(db *Database) *RecurrenceRuleRepository {
	return &RecurrenceRuleRepository{collection: db.DB.Collection("recurrence_rules")}
}

func NewRecurrenceOccurrenceRepository(db *Database) *RecurrenceOccurrenceRepository {
	return &RecurrenceOccurrenceRepository{collection: db.DB.Collection("recurrence_occurrences")}
}

func (r *RecurrenceRuleRepository) Create(ctx context.Context, value recurrence.Rule) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, recurrenceRuleDocument(value))

	return mapError(err)
}

func (r *RecurrenceRuleRepository) Get(ctx context.Context, id string) (recurrence.Rule, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value recurrenceRuleDTO

	err := r.collection.FindOne(ctx, bson.M{"id": id}).Decode(&value)
	if err != nil {
		return recurrence.Rule{}, mapError(err)
	}

	return value.rule(), nil
}

func (r *RecurrenceRuleRepository) GetByIdempotencyKey(
	ctx context.Context,
	ownerID string,
	target recurrence.Target,
	targetID, key string,
) (recurrence.Rule, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value recurrenceRuleDTO

	err := r.collection.FindOne(ctx, bson.M{
		"ownerid": ownerID, "target": target, "targetid": targetID, "idempotencykey": key,
	}).Decode(&value)
	if err != nil {
		return recurrence.Rule{}, mapError(err)
	}

	return value.rule(), nil
}

func (r *RecurrenceRuleRepository) ListActive(ctx context.Context) ([]recurrence.Rule, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"paused":     bson.M{"$ne": true},
		"archivedat": bson.M{"$exists": false},
	})
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []recurrenceRuleDTO
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]recurrence.Rule, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.rule())
	}

	return values, nil
}

// ListByTarget returns an owner's rules for a target, oldest first. Rules are stored with the
// driver's default lowercase field names.
func (r *RecurrenceRuleRepository) ListByTarget(
	ctx context.Context,
	ownerID string,
	target recurrence.Target,
	targetID string,
) ([]recurrence.Rule, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(
		ctx,
		bson.M{"ownerid": ownerID, "target": target, "targetid": targetID},
		options.Find().SetSort(bson.D{{Key: "createdat", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var documents []recurrenceRuleDTO
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]recurrence.Rule, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.rule())
	}

	return values, nil
}

func (r *RecurrenceRuleRepository) Update(ctx context.Context, value recurrence.Rule) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{"id": value.ID, "version": value.Version - 1},
		recurrenceRuleDocument(value),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *RecurrenceOccurrenceRepository) CreateIfAbsent(
	ctx context.Context,
	value recurrence.Occurrence,
) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	doc := bson.M{
		"rule_id": value.RuleID, "occurrence_start": value.StartAt.UTC(),
		"target": value.Target, "target_id": value.TargetID, "created_at": value.CreatedAt.UTC(),
	}

	_, err := r.collection.InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}

	return err == nil, mapError(err)
}

func (r *RecurrenceOccurrenceRepository) CountByRule(ctx context.Context, ruleID string) (int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	count, err := r.collection.CountDocuments(ctx, bson.M{"rule_id": ruleID})

	return int(count), mapError(err)
}

func (r *RecurrenceOccurrenceRepository) LastByRule(
	ctx context.Context,
	ruleID string,
) (time.Time, bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value struct {
		StartAt time.Time `bson:"occurrence_start"`
	}

	err := r.collection.FindOne(ctx, bson.M{"rule_id": ruleID},
		options.FindOne().SetSort(bson.D{{Key: "occurrence_start", Value: -1}}),
	).Decode(&value)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return time.Time{}, false, nil
		}

		return time.Time{}, false, mapError(err)
	}

	return value.StartAt.UTC(), true, nil
}

func (r *RecurrenceOccurrenceRepository) Get(
	ctx context.Context,
	ruleID string,
	at time.Time,
) (recurrence.Occurrence, bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value struct {
		RuleID    string            `bson:"rule_id"`
		StartAt   time.Time         `bson:"occurrence_start"`
		Target    recurrence.Target `bson:"target"`
		TargetID  string            `bson:"target_id"`
		CreatedAt time.Time         `bson:"created_at"`
	}

	err := r.collection.FindOne(ctx, bson.M{"rule_id": ruleID, "occurrence_start": at.UTC()}).Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return recurrence.Occurrence{}, false, nil
	}

	if err != nil {
		return recurrence.Occurrence{}, false, mapError(err)
	}

	return recurrence.Occurrence{
		RuleID:    value.RuleID,
		StartAt:   value.StartAt.UTC(),
		Target:    value.Target,
		TargetID:  value.TargetID,
		CreatedAt: value.CreatedAt.UTC(),
	}, true, nil
}

func recurrenceRuleIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "target", Value: 1}, {Key: "target_id", Value: 1}, {Key: "archivedat", Value: 1}}},
		{
			Keys: bson.D{
				{Key: "ownerid", Value: 1},
				{Key: "target", Value: 1},
				{Key: "targetid", Value: 1},
				{Key: "idempotencykey", Value: 1},
			},
			Options: options.Index().SetUnique(true).SetPartialFilterExpression(
				bson.M{"idempotencykey": bson.M{"$exists": true}},
			),
		},
	}
}

func recurrenceOccurrenceIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "rule_id", Value: 1}, {Key: "occurrence_start", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
}
