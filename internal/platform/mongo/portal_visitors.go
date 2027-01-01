package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/visitor"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	portalVisitorsCollection        = "portal_visitors"
	portalVisitorSessionsCollection = "portal_visitor_sessions"
)

type portalVisitorDTO struct {
	ID         string    `bson:"_id"`
	Provider   string    `bson:"provider"`
	ProviderID string    `bson:"provider_id"`
	Login      string    `bson:"login"`
	AvatarURL  string    `bson:"avatar_url"`
	Blocked    bool      `bson:"blocked"`
	CreatedAt  time.Time `bson:"created_at"`
	LastSeenAt time.Time `bson:"last_seen_at"`
}

type portalVisitorSessionDTO struct {
	TokenHash string    `bson:"_id"`
	VisitorID string    `bson:"visitor_id"`
	CreatedAt time.Time `bson:"created_at"`
	ExpiresAt time.Time `bson:"expires_at"`
}

// PortalVisitorRepository stores the people who signed in to the portal, and
// their sessions. It is separate from the household members and their tokens.
type PortalVisitorRepository struct {
	visitors *safeCollection
	sessions *safeCollection
}

func portalVisitorIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "provider", Value: 1}, {Key: "provider_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

func portalVisitorSessionIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "visitor_id", Value: 1}}},
		{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
	}
}

func NewPortalVisitorRepository(db *Database) *PortalVisitorRepository {
	return &PortalVisitorRepository{
		visitors: db.DB.Collection(portalVisitorsCollection),
		sessions: db.DB.Collection(portalVisitorSessionsCollection),
	}
}

func portalVisitorFromDTO(dto portalVisitorDTO) visitor.Visitor {
	return visitor.Visitor{
		ID: dto.ID, Provider: dto.Provider, ProviderID: dto.ProviderID, Login: dto.Login,
		AvatarURL: dto.AvatarURL, Blocked: dto.Blocked, CreatedAt: dto.CreatedAt, LastSeenAt: dto.LastSeenAt,
	}
}

func (r *PortalVisitorRepository) Upsert(ctx context.Context, value visitor.Visitor) (visitor.Visitor, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto portalVisitorDTO

	err := r.visitors.FindOneAndUpdate(
		ctx,
		bson.M{"provider": value.Provider, "provider_id": value.ProviderID},
		bson.M{
			"$set": bson.M{"login": value.Login, "avatar_url": value.AvatarURL, "last_seen_at": value.LastSeenAt},
			"$setOnInsert": bson.M{
				"_id": value.ID, "blocked": false, "created_at": value.CreatedAt,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&dto)
	if err != nil {
		return visitor.Visitor{}, mapError(err)
	}

	return portalVisitorFromDTO(dto), nil
}

func (r *PortalVisitorRepository) Get(ctx context.Context, id string) (visitor.Visitor, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto portalVisitorDTO
	if err := r.visitors.FindOne(ctx, bson.M{"_id": id}).Decode(&dto); err != nil {
		return visitor.Visitor{}, mapError(err)
	}

	return portalVisitorFromDTO(dto), nil
}

func (r *PortalVisitorRepository) List(ctx context.Context) ([]visitor.Visitor, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.visitors.Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "last_seen_at", Value: -1}}).SetLimit(500),
	)
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalVisitorDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]visitor.Visitor, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, portalVisitorFromDTO(dto))
	}

	return out, nil
}

func (r *PortalVisitorRepository) SetBlocked(ctx context.Context, id string, blocked bool) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.visitors.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"blocked": blocked}})

	return mapError(err)
}

func (r *PortalVisitorRepository) CreateSession(ctx context.Context, value visitor.Session) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.sessions.InsertOne(ctx, portalVisitorSessionDTO{
		TokenHash: value.TokenHash, VisitorID: value.VisitorID, CreatedAt: value.CreatedAt, ExpiresAt: value.ExpiresAt,
	})

	return mapError(err)
}

func (r *PortalVisitorRepository) FindSession(ctx context.Context, tokenHash string) (visitor.Session, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto portalVisitorSessionDTO
	if err := r.sessions.FindOne(ctx, bson.M{"_id": tokenHash}).Decode(&dto); err != nil {
		return visitor.Session{}, mapError(err)
	}

	return visitor.Session{
		TokenHash: dto.TokenHash, VisitorID: dto.VisitorID, CreatedAt: dto.CreatedAt, ExpiresAt: dto.ExpiresAt,
	}, nil
}

func (r *PortalVisitorRepository) DeleteSession(ctx context.Context, tokenHash string) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.sessions.DeleteOne(ctx, bson.M{"_id": tokenHash})

	return mapError(err)
}

func (r *PortalVisitorRepository) DeleteSessionsOf(ctx context.Context, visitorID string) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.sessions.DeleteMany(ctx, bson.M{"visitor_id": visitorID})

	return mapError(err)
}
