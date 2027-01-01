package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/selfupdate"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	selfUpdateCollection = "self_update"
	selfUpdateID         = "state"
)

type selfUpdateRequestDTO struct {
	Version     string    `bson:"version"`
	RequestedBy string    `bson:"requested_by"`
	RequestedAt time.Time `bson:"requested_at"`
	UpdatedAt   time.Time `bson:"updated_at"`
	Status      string    `bson:"status"`
	Message     string    `bson:"message,omitempty"`
}

type selfUpdateDTO struct {
	Request     *selfUpdateRequestDTO `bson:"request,omitempty"`
	AgentSeenAt time.Time             `bson:"agent_seen_at,omitempty"`
}

// SelfUpdateRepository stores the single document of the update feature. The
// two fields are written independently, so the agent's sign of life never
// overwrites a request.
type SelfUpdateRepository struct {
	collection *mongo.Collection
}

func NewSelfUpdateRepository(db *Database) *SelfUpdateRepository {
	return &SelfUpdateRepository{collection: db.DB.Collection(selfUpdateCollection)}
}

func (r *SelfUpdateRepository) Load(ctx context.Context) (selfupdate.State, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto selfUpdateDTO

	err := r.collection.FindOne(ctx, bson.M{"_id": selfUpdateID}).Decode(&dto)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return selfupdate.State{}, nil
	}

	if err != nil {
		return selfupdate.State{}, mapError(err)
	}

	return selfUpdateFromDTO(dto), nil
}

func selfUpdateFromDTO(dto selfUpdateDTO) selfupdate.State {
	state := selfupdate.State{AgentSeenAt: dto.AgentSeenAt}

	if dto.Request != nil {
		state.Request = &selfupdate.Request{
			Version: dto.Request.Version, RequestedBy: dto.Request.RequestedBy,
			RequestedAt: dto.Request.RequestedAt, UpdatedAt: dto.Request.UpdatedAt,
			Status: dto.Request.Status, Message: dto.Request.Message,
		}
	}

	return state
}

func (r *SelfUpdateRepository) SaveRequest(ctx context.Context, request selfupdate.Request) error {
	dto := selfUpdateRequestDTO{
		Version: request.Version, RequestedBy: request.RequestedBy, RequestedAt: request.RequestedAt,
		UpdatedAt: request.UpdatedAt, Status: request.Status, Message: request.Message,
	}

	return r.upsert(ctx, bson.M{"request": dto})
}

func (r *SelfUpdateRepository) TouchAgent(ctx context.Context, at time.Time) error {
	return r.upsert(ctx, bson.M{"agent_seen_at": at})
}

func (r *SelfUpdateRepository) upsert(ctx context.Context, set bson.M) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.UpdateOne(
		ctx, bson.M{"_id": selfUpdateID}, bson.M{"$set": set}, options.UpdateOne().SetUpsert(true),
	)

	return mapError(err)
}
