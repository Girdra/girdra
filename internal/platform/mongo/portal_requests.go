package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/portal"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const portalRequestsCollection = "portal_requests"

type portalRequestDTO struct {
	ID           string     `bson:"_id"`
	OwnerID      string     `bson:"owner_id"`
	ItemID       string     `bson:"item_id"`
	ListID       string     `bson:"list_id"`
	VisitorID    string     `bson:"visitor_id"`
	VisitorLogin string     `bson:"visitor_login"`
	Title        string     `bson:"title"`
	Contact      string     `bson:"contact"`
	State        string     `bson:"state"`
	Reason       string     `bson:"reason"`
	MergedInto   string     `bson:"merged_into"`
	CreatedAt    time.Time  `bson:"created_at"`
	DecidedAt    *time.Time `bson:"decided_at"`
}

// PortalRequestRepository stores the requests that visitors send to the portal.
type PortalRequestRepository struct {
	collection *safeCollection
}

func portalRequestIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "state", Value: 1}, {Key: "created_at", Value: 1}}},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "visitor_id", Value: 1}, {Key: "created_at", Value: -1}}},
		{Keys: bson.D{{Key: "item_id", Value: 1}}},
	}
}

func NewPortalRequestRepository(db *Database) *PortalRequestRepository {
	return &PortalRequestRepository{collection: db.DB.Collection(portalRequestsCollection)}
}

func portalRequestToDTO(owner string, value portal.Request) portalRequestDTO {
	return portalRequestDTO{
		ID: value.ID, OwnerID: owner, ItemID: value.ItemID, ListID: value.ListID, VisitorID: value.VisitorID,
		VisitorLogin: value.VisitorLogin, Title: value.Title, Contact: value.Contact, State: string(value.State),
		Reason: value.Reason, MergedInto: value.MergedInto, CreatedAt: value.CreatedAt, DecidedAt: value.DecidedAt,
	}
}

func portalRequestFromDTO(dto portalRequestDTO) portal.Request {
	return portal.Request{
		ID: dto.ID, ItemID: dto.ItemID, ListID: dto.ListID, VisitorID: dto.VisitorID, VisitorLogin: dto.VisitorLogin,
		Title: dto.Title, Contact: dto.Contact, State: portal.RequestState(dto.State), Reason: dto.Reason,
		MergedInto: dto.MergedInto, CreatedAt: dto.CreatedAt, DecidedAt: dto.DecidedAt,
	}
}

func (r *PortalRequestRepository) CreateRequest(ctx context.Context, owner string, value portal.Request) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, portalRequestToDTO(owner, value))

	return mapError(err)
}

func (r *PortalRequestRepository) GetRequest(ctx context.Context, owner, id string) (portal.Request, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto portalRequestDTO
	if err := r.collection.FindOne(ctx, bson.M{"_id": id, "owner_id": owner}).Decode(&dto); err != nil {
		return portal.Request{}, mapError(err)
	}

	return portalRequestFromDTO(dto), nil
}

func (r *PortalRequestRepository) find(
	ctx context.Context,
	filter bson.M,
	sort bson.D,
) ([]portal.Request, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, filter, options.Find().SetSort(sort).SetLimit(500))
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalRequestDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]portal.Request, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, portalRequestFromDTO(dto))
	}

	return out, nil
}

func (r *PortalRequestRepository) ListRequests(
	ctx context.Context,
	owner string,
	state portal.RequestState,
) ([]portal.Request, error) {
	return r.find(ctx, bson.M{"owner_id": owner, "state": string(state)}, bson.D{{Key: "created_at", Value: 1}})
}

func (r *PortalRequestRepository) ListRequestsByVisitor(
	ctx context.Context,
	owner, visitorID string,
) ([]portal.Request, error) {
	return r.find(
		ctx,
		bson.M{"owner_id": owner, "visitor_id": visitorID},
		bson.D{{Key: "created_at", Value: -1}},
	)
}

func (r *PortalRequestRepository) UpdateRequest(ctx context.Context, owner string, value portal.Request) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{"_id": value.ID, "owner_id": owner},
		portalRequestToDTO(owner, value),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return mapError(mongo.ErrNoDocuments)
	}

	return nil
}

func (r *PortalRequestRepository) CountRequestsSince(
	ctx context.Context,
	owner, visitorID string,
	since time.Time,
) (int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	count, err := r.collection.CountDocuments(
		ctx,
		bson.M{"owner_id": owner, "visitor_id": visitorID, "created_at": bson.M{"$gte": since}},
	)

	return int(count), mapError(err)
}
