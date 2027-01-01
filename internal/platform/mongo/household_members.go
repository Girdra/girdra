package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const householdMembersCollection = "household_members"

type householdMemberDTO struct {
	ID                       string            `bson:"_id"`
	OwnerID                  string            `bson:"owner_id"`
	Email                    string            `bson:"email"`
	Name                     string            `bson:"name,omitempty"`
	Picture                  string            `bson:"picture,omitempty"`
	Role                     string            `bson:"role"`
	Apps                     []string          `bson:"apps,omitempty"`
	ApplicationRoleOverrides map[string]string `bson:"application_role_overrides,omitempty"`
	Status                   string            `bson:"status"`
	InvitedBy                string            `bson:"invited_by,omitempty"`
	InvitedAt                time.Time         `bson:"invited_at"`
	AcceptedAt               *time.Time        `bson:"accepted_at,omitempty"`
	LastLoginAt              *time.Time        `bson:"last_login_at,omitempty"`
	Version                  uint64            `bson:"version"`
	ArchivedAt               *time.Time        `bson:"archived_at,omitempty"`
	CreatedAt                time.Time         `bson:"created_at"`
	UpdatedAt                time.Time         `bson:"updated_at"`
}

func householdMemberIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

// HouseholdMemberRepository stores the invited members of a household.
type HouseholdMemberRepository struct {
	collection *mongo.Collection
}

func NewHouseholdMemberRepository(db *Database) *HouseholdMemberRepository {
	return &HouseholdMemberRepository{collection: db.DB.Collection(householdMembersCollection)}
}

func householdMemberToDTO(value household.Member) householdMemberDTO {
	return householdMemberDTO{
		ID: value.ID, OwnerID: value.OwnerID, Email: value.Email, Name: value.Name, Picture: value.Picture,
		Role: string(value.Role),
		Apps: append([]string{}, value.Apps...), Status: string(value.Status),
		ApplicationRoleOverrides: cloneHouseholdRoleOverrides(value.ApplicationRoleOverrides),
		InvitedBy:                value.InvitedBy, InvitedAt: value.InvitedAt, AcceptedAt: value.AcceptedAt,
		LastLoginAt: value.LastLoginAt, Version: value.Version, ArchivedAt: value.ArchivedAt,
		CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func householdMemberFromDTO(value householdMemberDTO) household.Member {
	return household.Member{
		ID: value.ID, OwnerID: value.OwnerID, Email: value.Email, Name: value.Name, Picture: value.Picture,
		Role: actor.Role(value.Role),
		Apps: append([]string{}, value.Apps...), Status: household.Status(value.Status),
		ApplicationRoleOverrides: cloneHouseholdRoleOverrides(value.ApplicationRoleOverrides),
		InvitedBy:                value.InvitedBy, InvitedAt: value.InvitedAt.UTC(), AcceptedAt: value.AcceptedAt,
		LastLoginAt: value.LastLoginAt, Version: value.Version, Archive: domain.Archive{ArchivedAt: value.ArchivedAt},
		CreatedAt: value.CreatedAt.UTC(), UpdatedAt: value.UpdatedAt.UTC(),
	}
}

func cloneHouseholdRoleOverrides(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}

	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}

	return result
}

func (r *HouseholdMemberRepository) Create(ctx context.Context, value household.Member) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, householdMemberToDTO(value))

	return mapError(err)
}

func (r *HouseholdMemberRepository) findOne(ctx context.Context, filter bson.M) (household.Member, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var value householdMemberDTO
	if err := r.collection.FindOne(ctx, filter).Decode(&value); err != nil {
		return household.Member{}, mapError(err)
	}

	return householdMemberFromDTO(value), nil
}

func (r *HouseholdMemberRepository) Get(ctx context.Context, ownerID, id string) (household.Member, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID})
}

func (r *HouseholdMemberRepository) FindByEmail(
	ctx context.Context,
	ownerID, email string,
) (household.Member, error) {
	return r.findOne(ctx, bson.M{"owner_id": ownerID, "email": email})
}

func (r *HouseholdMemberRepository) List(ctx context.Context, ownerID string) ([]household.Member, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(
		ctx,
		bson.M{"owner_id": ownerID},
		options.Find().SetSort(bson.D{{Key: "archived_at", Value: 1}, {Key: "invited_at", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}

	var values []householdMemberDTO
	if err = cursor.All(ctx, &values); err != nil {
		return nil, mapError(err)
	}

	result := make([]household.Member, 0, len(values))
	for _, value := range values {
		result = append(result, householdMemberFromDTO(value))
	}

	return result, nil
}

// Update replaces the member when its version is expectedVersion, and
// increments the version.
func (r *HouseholdMemberRepository) Update(
	ctx context.Context,
	value household.Member,
	expectedVersion uint64,
) (household.Member, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	dto := householdMemberToDTO(value)
	dto.Version = expectedVersion + 1

	var updated householdMemberDTO

	err := r.collection.FindOneAndReplace(
		ctx,
		bson.M{"_id": value.ID, "owner_id": value.OwnerID, "version": expectedVersion},
		dto,
		options.FindOneAndReplace().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return household.Member{}, domain.ErrConflict
	}

	if err != nil {
		return household.Member{}, mapError(err)
	}

	return householdMemberFromDTO(updated), nil
}
