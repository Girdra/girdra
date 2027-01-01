package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/job"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type jobDTO struct {
	ID               string            `bson:"id"`
	Kind             string            `bson:"kind"`
	Status           string            `bson:"status"`
	Payload          map[string]string `bson:"payload,omitempty"`
	ScheduledAt      time.Time         `bson:"scheduled_at"`
	StartedAt        *time.Time        `bson:"started_at,omitempty"`
	FinishedAt       *time.Time        `bson:"finished_at,omitempty"`
	LockedUntil      *time.Time        `bson:"locked_until,omitempty"`
	Attempts         int               `bson:"attempts"`
	LastError        string            `bson:"last_error,omitempty"`
	DeduplicationKey string            `bson:"deduplication_key,omitempty"`
	CreatedAt        time.Time         `bson:"created_at"`
	UpdatedAt        time.Time         `bson:"updated_at"`
}

type JobRepository struct{ collection *mongo.Collection }

func NewJobRepository(db *Database) *JobRepository {
	return &JobRepository{collection: db.DB.Collection("jobs")}
}

func jobFromDTO(v jobDTO) job.Job {
	return job.Job{
		ID:               v.ID,
		Kind:             v.Kind,
		Status:           job.Status(v.Status),
		Payload:          v.Payload,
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

func jobToDTO(v job.Job) jobDTO {
	return jobDTO{
		ID:               v.ID,
		Kind:             v.Kind,
		Status:           string(v.Status),
		Payload:          v.Payload,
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

func (r *JobRepository) Enqueue(ctx context.Context, value job.Job) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, jobToDTO(value))

	return mapError(err)
}

func (r *JobRepository) EnqueueUnique(
	ctx context.Context,
	value job.Job,
) (bool, error) {
	if value.DeduplicationKey == "" {
		return false, r.Enqueue(ctx, value)
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"deduplication_key": value.DeduplicationKey},
		bson.M{"$setOnInsert": jobToDTO(value)},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return false, mapError(err)
	}

	return result.UpsertedCount == 1, nil
}

func (r *JobRepository) ClaimDue(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
) (job.Job, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	locked := now.Add(lease)
	filter := bson.M{"$or": bson.A{
		bson.M{
			"status": bson.M{
				"$in": bson.A{
					string(job.StatusPending),
					string(job.StatusFailed),
				},
			},
			"scheduled_at": bson.M{"$lte": now},
		},
		bson.M{
			"status":       string(job.StatusRunning),
			"locked_until": bson.M{"$lt": now},
		},
	}}
	update := bson.M{
		"$set": bson.M{
			"status":       string(job.StatusRunning),
			"locked_until": locked,
			"started_at":   now,
			"updated_at":   now,
		},
		"$inc": bson.M{"attempts": 1},
	}

	var value jobDTO

	err := r.collection.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetSort(bson.D{{Key: "scheduled_at", Value: 1}}).SetReturnDocument(options.After)).
		Decode(&value)
	if err != nil {
		return job.Job{}, mapError(err)
	}

	return jobFromDTO(value), nil
}

func (r *JobRepository) Complete(
	ctx context.Context,
	id string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "status": string(job.StatusRunning)},
		bson.M{
			"$set": bson.M{
				"status":      string(job.StatusSucceeded),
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

func (r *JobRepository) DeadLetter(
	ctx context.Context,
	id, message string,
	now time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "status": string(job.StatusRunning)},
		bson.M{
			"$set": bson.M{
				"status":      string(job.StatusDeadLetter),
				"last_error":  message,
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

func (r *JobRepository) Replay(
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
					string(job.StatusFailed),
					string(job.StatusDeadLetter),
				},
			},
		},
		bson.M{
			"$set": bson.M{
				"status":       string(job.StatusPending),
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

func (r *JobRepository) Fail(
	ctx context.Context,
	id, message string,
	now, next time.Time,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"id": id, "status": string(job.StatusRunning)},
		bson.M{
			"$set": bson.M{
				"status":       string(job.StatusFailed),
				"last_error":   message,
				"finished_at":  now,
				"scheduled_at": next,
				"updated_at":   now,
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
