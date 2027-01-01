package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/securityaudit"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const securityAuditCollection = "security_audit"

type SecurityAuditRepository struct{ collection *mongo.Collection }

type securityAuditDTO struct {
	ID        string    `bson:"id"`
	OwnerID   string    `bson:"owner_id"`
	Actor     string    `bson:"actor"`
	Action    string    `bson:"action"`
	Resource  string    `bson:"resource"`
	Outcome   string    `bson:"outcome"`
	CreatedAt time.Time `bson:"created_at"`
}

func NewSecurityAuditRepository(db *Database) *SecurityAuditRepository {
	return &SecurityAuditRepository{collection: db.DB.Collection(securityAuditCollection)}
}

func (r *SecurityAuditRepository) Create(ctx context.Context, event securityaudit.Event) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, securityAuditDTO{
		ID: event.ID, OwnerID: event.OwnerID, Actor: event.Actor,
		Action: event.Action, Resource: event.Resource, Outcome: event.Outcome,
		CreatedAt: event.CreatedAt.UTC(),
	})

	return mapError(err)
}

func (r *SecurityAuditRepository) List(
	ctx context.Context,
	owner string,
	filter securityaudit.Filter,
) ([]securityaudit.Event, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	query := bson.M{"owner_id": owner}
	if filter.Action != "" {
		query["action"] = filter.Action
	}

	createdAt := bson.M{}
	if filter.From != nil {
		createdAt["$gte"] = filter.From.UTC()
	}

	if filter.To != nil {
		createdAt["$lte"] = filter.To.UTC()
	}

	if len(createdAt) > 0 {
		query["created_at"] = createdAt
	}

	cursor, err := r.collection.Find(
		ctx, query,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(int64(filter.Limit)),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	events := make([]securityaudit.Event, 0)

	for cursor.Next(ctx) {
		var value securityAuditDTO
		if err := cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		events = append(events, securityaudit.Event{
			ID: value.ID, OwnerID: value.OwnerID, Actor: value.Actor,
			Action: value.Action, Resource: value.Resource, Outcome: value.Outcome,
			CreatedAt: value.CreatedAt.UTC(),
		})
	}

	if err := cursor.Err(); err != nil {
		return nil, mapError(err)
	}

	return events, nil
}
