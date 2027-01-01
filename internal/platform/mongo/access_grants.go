package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const accessGrantsCollection = "access_grants"

type accessGrantDTO struct {
	ID         string     `bson:"_id"`
	OwnerID    string     `bson:"owner_id"`
	MemberID   string     `bson:"member_id"`
	Level      string     `bson:"level"`
	ResourceID string     `bson:"resource_id"`
	Permission string     `bson:"permission"`
	GrantedBy  string     `bson:"granted_by,omitempty"`
	Version    uint64     `bson:"version"`
	ArchivedAt *time.Time `bson:"archived_at,omitempty"`
	CreatedAt  time.Time  `bson:"created_at"`
	UpdatedAt  time.Time  `bson:"updated_at"`
}

func accessGrantIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "member_id", Value: 1},
				{Key: "level", Value: 1},
				{Key: "resource_id", Value: 1},
			},
			Options: options.Index().SetUnique(true),
		},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "level", Value: 1}, {Key: "resource_id", Value: 1}}},
	}
}

// AccessGrantRepository stores what is shared with each member of a household.
type AccessGrantRepository struct {
	collection *mongo.Collection
}

func NewAccessGrantRepository(db *Database) *AccessGrantRepository {
	return &AccessGrantRepository{collection: db.DB.Collection(accessGrantsCollection)}
}

func accessGrantToDTO(value access.Grant) accessGrantDTO {
	return accessGrantDTO{
		ID: value.ID, OwnerID: value.OwnerID, MemberID: value.MemberID, Level: string(value.Level),
		ResourceID: value.ResourceID, Permission: string(value.Permission), GrantedBy: value.GrantedBy,
		Version: value.Version, ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func accessGrantFromDTO(value accessGrantDTO) access.Grant {
	return access.Grant{
		ID: value.ID, OwnerID: value.OwnerID, MemberID: value.MemberID, Level: access.Level(value.Level),
		ResourceID: value.ResourceID, Permission: access.Permission(value.Permission), GrantedBy: value.GrantedBy,
		Version: value.Version, Archive: domain.Archive{ArchivedAt: value.ArchivedAt},
		CreatedAt: value.CreatedAt.UTC(), UpdatedAt: value.UpdatedAt.UTC(),
	}
}

func (r *AccessGrantRepository) Create(ctx context.Context, value access.Grant) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, accessGrantToDTO(value))

	return mapError(err)
}

func (r *AccessGrantRepository) findOne(ctx context.Context, filter bson.M) (access.Grant, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value accessGrantDTO
	if err := r.collection.FindOne(ctx, filter).Decode(&value); err != nil {
		return access.Grant{}, mapError(err)
	}

	return accessGrantFromDTO(value), nil
}

func (r *AccessGrantRepository) Get(ctx context.Context, ownerID, id string) (access.Grant, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID})
}

func (r *AccessGrantRepository) Find(
	ctx context.Context,
	ownerID, memberID string,
	level access.Level,
	resourceID string,
) (access.Grant, error) {
	return r.findOne(ctx, bson.M{
		"owner_id": ownerID, "member_id": memberID, "level": string(level), "resource_id": resourceID,
	})
}

func (r *AccessGrantRepository) list(ctx context.Context, filter bson.M) ([]access.Grant, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter["archived_at"] = bson.M{"$exists": false}

	cursor, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		return nil, mapError(err)
	}

	var values []accessGrantDTO
	if err = cursor.All(ctx, &values); err != nil {
		return nil, mapError(err)
	}

	result := make([]access.Grant, 0, len(values))
	for _, value := range values {
		result = append(result, accessGrantFromDTO(value))
	}

	return result, nil
}

func (r *AccessGrantRepository) ListByMember(ctx context.Context, ownerID, memberID string) ([]access.Grant, error) {
	return r.list(ctx, bson.M{"owner_id": ownerID, "member_id": memberID})
}

func (r *AccessGrantRepository) ListByResource(
	ctx context.Context,
	ownerID string,
	level access.Level,
	resourceID string,
) ([]access.Grant, error) {
	return r.list(ctx, bson.M{"owner_id": ownerID, "level": string(level), "resource_id": resourceID})
}

// Update replaces the grant when its version is expectedVersion, and
// increments the version.
func (r *AccessGrantRepository) Update(
	ctx context.Context,
	value access.Grant,
	expectedVersion uint64,
) (access.Grant, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	dto := accessGrantToDTO(value)
	dto.Version = expectedVersion + 1

	var updated accessGrantDTO

	err := r.collection.FindOneAndReplace(
		ctx,
		bson.M{"_id": value.ID, "owner_id": value.OwnerID, "version": expectedVersion},
		dto,
		options.FindOneAndReplace().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return access.Grant{}, domain.ErrConflict
	}

	if err != nil {
		return access.Grant{}, mapError(err)
	}

	return accessGrantFromDTO(updated), nil
}
