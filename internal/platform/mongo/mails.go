package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mailqueue"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mailDTO struct {
	ID               string     `bson:"id"`
	From             string     `bson:"from"`
	Recipients       []string   `bson:"recipients"`
	Subject          string     `bson:"subject"`
	Body             string     `bson:"body"`
	Status           string     `bson:"status"`
	ScheduledAt      time.Time  `bson:"scheduled_at"`
	StartedAt        *time.Time `bson:"started_at,omitempty"`
	FinishedAt       *time.Time `bson:"finished_at,omitempty"`
	LockedUntil      *time.Time `bson:"locked_until,omitempty"`
	Attempts         int        `bson:"attempts"`
	LastError        string     `bson:"last_error,omitempty"`
	DeduplicationKey string     `bson:"deduplication_key,omitempty"`
	CreatedAt        time.Time  `bson:"created_at"`
	UpdatedAt        time.Time  `bson:"updated_at"`
}

type MailRepository struct{ collection *mongo.Collection }

func NewMailRepository(db *Database) *MailRepository {
	return &MailRepository{collection: db.DB.Collection("mail_queue")}
}

func mailFromDTO(v mailDTO) mailqueue.Mail {
	return mailqueue.Mail{
		ID:               v.ID,
		From:             v.From,
		Recipients:       append([]string(nil), v.Recipients...),
		Subject:          v.Subject,
		Body:             v.Body,
		Status:           v.Status,
		ScheduledAt:      v.ScheduledAt.UTC(),
		StartedAt:        v.StartedAt,
		FinishedAt:       v.FinishedAt,
		LockedUntil:      v.LockedUntil,
		Attempts:         v.Attempts,
		LastError:        v.LastError,
		DeduplicationKey: v.DeduplicationKey,
		CreatedAt:        v.CreatedAt.UTC(),
		UpdatedAt:        v.UpdatedAt.UTC(),
	}
}

func mailToDTO(v mailqueue.Mail) mailDTO {
	return mailDTO{
		ID:               v.ID,
		From:             v.From,
		Recipients:       append([]string(nil), v.Recipients...),
		Subject:          v.Subject,
		Body:             v.Body,
		Status:           v.Status,
		ScheduledAt:      v.ScheduledAt.UTC(),
		StartedAt:        v.StartedAt,
		FinishedAt:       v.FinishedAt,
		LockedUntil:      v.LockedUntil,
		Attempts:         v.Attempts,
		LastError:        v.LastError,
		DeduplicationKey: v.DeduplicationKey,
		CreatedAt:        v.CreatedAt.UTC(),
		UpdatedAt:        v.UpdatedAt.UTC(),
	}
}

func (r *MailRepository) Enqueue(
	ctx context.Context,
	value mailqueue.Mail,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := value.Validate(); err != nil {
		return err
	}

	_, err := r.collection.InsertOne(ctx, mailToDTO(value))

	return mapError(err)
}

func (r *MailRepository) EnqueueUnique(
	ctx context.Context,
	value mailqueue.Mail,
) (bool, error) {
	if value.DeduplicationKey == "" {
		return false, r.Enqueue(ctx, value)
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if err := value.Validate(); err != nil {
		return false, err
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"deduplication_key": value.DeduplicationKey},
		bson.M{"$setOnInsert": mailToDTO(value)},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return false, mapError(err)
	}

	return result.UpsertedCount == 1, nil
}

func (r *MailRepository) ClaimDue(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
) (mailqueue.Mail, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	locked := now.Add(lease)
	filter := bson.M{"$or": bson.A{
		bson.M{
			"status": bson.M{
				"$in": bson.A{mailqueue.StatusQueued, mailqueue.StatusFailed},
			},
			"scheduled_at": bson.M{"$lte": now},
		},
		bson.M{
			"status":       mailqueue.StatusSending,
			"locked_until": bson.M{"$lt": now},
		},
	}}
	update := bson.M{
		"$set": bson.M{
			"status":       mailqueue.StatusSending,
			"locked_until": locked,
			"started_at":   now,
			"updated_at":   now,
		},
		"$inc": bson.M{"attempts": 1},
	}

	var value mailDTO
	if err := r.collection.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetSort(bson.D{{Key: "scheduled_at", Value: 1}}).SetReturnDocument(options.After)).
		Decode(&value); err != nil {
		return mailqueue.Mail{}, mapError(err)
	}

	return mailFromDTO(value), nil
}

func (r *MailRepository) MarkSent(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "status": mailqueue.StatusSending},
		bson.M{
			"$set": bson.M{
				"status":      mailqueue.StatusSent,
				"finished_at": now,
				"updated_at":  now,
			},
			"$unset": bson.M{"locked_until": ""},
		},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *MailRepository) MarkFailed(
	ctx context.Context,
	id, message string,
	now, next time.Time,
	maxAttempts int,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	status := mailqueue.StatusFailed

	if maxAttempts > 0 {
		var current mailDTO

		if err := r.collection.FindOne(ctx, bson.M{"id": id, "status": mailqueue.StatusSending}).
			Decode(&current); err != nil {
			return mapError(err)
		}

		if current.Attempts >= maxAttempts {
			status = mailqueue.StatusDeadLetter
		}
	}

	set := bson.M{"status": status, "last_error": message, "updated_at": now}
	if status == mailqueue.StatusDeadLetter {
		set["finished_at"] = now
	} else {
		set["scheduled_at"] = next
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "status": mailqueue.StatusSending},
		bson.M{"$set": set, "$unset": bson.M{"locked_until": ""}},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *MailRepository) MarkDeadLetter(
	ctx context.Context,
	id, message string,
	now time.Time,
) error {
	return r.MarkFailed(ctx, id, message, now, now, 1)
}

func (r *MailRepository) Replay(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{
			"id": id,
			"status": bson.M{
				"$in": bson.A{
					mailqueue.StatusFailed,
					mailqueue.StatusDeadLetter,
				},
			},
		},
		bson.M{
			"$set": bson.M{
				"status":       mailqueue.StatusQueued,
				"scheduled_at": now,
				"attempts":     0,
				"last_error":   "",
				"updated_at":   now,
			},
			"$unset": bson.M{
				"started_at":   "",
				"finished_at":  "",
				"locked_until": "",
			},
		},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}
