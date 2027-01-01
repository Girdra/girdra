package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/portal"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const portalHostsCollection = "portal_hosts"

type portalHostDTO struct {
	OwnerID   string    `bson:"owner_id"`
	Host      string    `bson:"host"`
	CreatedAt time.Time `bson:"created_at"`
}

// PortalHostRepository stores the domain names that serve the portal. A name
// is unique on the whole instance: the request is resolved from it alone.
type PortalHostRepository struct {
	collection *safeCollection
}

func portalHostIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "host", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

func NewPortalHostRepository(db *Database) *PortalHostRepository {
	return &PortalHostRepository{collection: db.DB.Collection(portalHostsCollection)}
}

func (r *PortalHostRepository) ListHosts(ctx context.Context, owner string) ([]portal.Host, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(
		ctx,
		bson.M{"owner_id": owner},
		options.Find().SetSort(bson.D{{Key: "host", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalHostDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]portal.Host, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, portal.Host{Name: dto.Host, CreatedAt: dto.CreatedAt})
	}

	return out, nil
}

func (r *PortalHostRepository) ListAllHosts(ctx context.Context) ([]string, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalHostDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]string, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, dto.Host)
	}

	return out, nil
}

func (r *PortalHostRepository) AddHost(ctx context.Context, owner string, host portal.Host) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, portalHostDTO{OwnerID: owner, Host: host.Name, CreatedAt: host.CreatedAt})

	return mapError(err)
}

func (r *PortalHostRepository) RemoveHost(ctx context.Context, owner, name string) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.DeleteOne(ctx, bson.M{"owner_id": owner, "host": name})

	return mapError(err)
}
