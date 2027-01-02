package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/portal"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const portalEngagementCollection = "portal_engagement"

// portalEngagementDTO is one vote or reaction. The _id is derived from what it
// marks, so the unique key of MongoDB is what keeps a visitor to one vote per
// item and one reaction per emoji, even under concurrent calls.
type portalEngagementDTO struct {
	ID        string    `bson:"_id"`
	OwnerID   string    `bson:"owner_id"`
	Kind      string    `bson:"kind"`
	ItemID    string    `bson:"item_id"`
	TargetID  string    `bson:"target_id"`
	VisitorID string    `bson:"visitor_id"`
	Emoji     string    `bson:"emoji,omitempty"`
	CreatedAt time.Time `bson:"created_at"`
}

// PortalEngagementRepository stores the votes and the reactions of visitors.
type PortalEngagementRepository struct {
	collection *safeCollection
}

func portalEngagementIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "kind", Value: 1}, {Key: "target_id", Value: 1}}},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "item_id", Value: 1}, {Key: "kind", Value: 1}}},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "visitor_id", Value: 1}, {Key: "kind", Value: 1}}},
	}
}

func NewPortalEngagementRepository(db *Database) *PortalEngagementRepository {
	return &PortalEngagementRepository{collection: db.DB.Collection(portalEngagementCollection)}
}

func (r *PortalEngagementRepository) Add(ctx context.Context, owner string, value portal.Engagement) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, portalEngagementDTO{
		ID: value.ID, OwnerID: owner, Kind: string(value.Kind), ItemID: value.ItemID, TargetID: value.TargetID,
		VisitorID: value.VisitorID, Emoji: value.Emoji, CreatedAt: value.CreatedAt,
	})
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}

	return err == nil, mapError(err)
}

func (r *PortalEngagementRepository) Remove(ctx context.Context, owner, id string) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id, "owner_id": owner})
	if err != nil {
		return false, mapError(err)
	}

	return result.DeletedCount > 0, nil
}

func (r *PortalEngagementRepository) countVotes(
	ctx context.Context,
	match bson.M,
) (map[string]int, error) {
	cursor, err := r.collection.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{"_id": "$target_id", "count": bson.M{"$sum": 1}}}},
	})
	if err != nil {
		return nil, mapError(err)
	}

	var rows []struct {
		ID    string `bson:"_id"`
		Count int    `bson:"count"`
	}
	if err = cursor.All(ctx, &rows); err != nil {
		return nil, mapError(err)
	}

	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.ID] = row.Count
	}

	return out, nil
}

func (r *PortalEngagementRepository) VoteCounts(
	ctx context.Context,
	owner string,
	itemIDs []string,
) (map[string]int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	return r.countVotes(
		ctx,
		bson.M{"owner_id": owner, "kind": string(portal.KindVote), "target_id": bson.M{"$in": itemIDs}},
	)
}

func (r *PortalEngagementRepository) TopVotes(ctx context.Context, owner string) (map[string]int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	return r.countVotes(ctx, bson.M{"owner_id": owner, "kind": string(portal.KindVote)})
}

func (r *PortalEngagementRepository) VotesOf(
	ctx context.Context,
	owner, visitorID string,
	itemIDs []string,
) ([]string, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"owner_id":   owner,
		"kind":       string(portal.KindVote),
		"visitor_id": visitorID,
		"target_id":  bson.M{"$in": itemIDs},
	})
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalEngagementDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]string, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, dto.TargetID)
	}

	return out, nil
}

func (r *PortalEngagementRepository) ReactionsOf(
	ctx context.Context,
	owner, itemID string,
) ([]portal.Engagement, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{
		"owner_id": owner, "kind": string(portal.KindReaction), "item_id": itemID,
	})
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalEngagementDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]portal.Engagement, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, portal.Engagement{
			ID: dto.ID, Kind: portal.EngagementKind(dto.Kind), ItemID: dto.ItemID, TargetID: dto.TargetID,
			VisitorID: dto.VisitorID, Emoji: dto.Emoji, CreatedAt: dto.CreatedAt,
		})
	}

	return out, nil
}
