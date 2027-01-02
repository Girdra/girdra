package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/portal"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const portalPublicationsCollection = "portal_publications"

type portalPublicationDTO struct {
	OwnerID         string    `bson:"owner_id"`
	Kind            string    `bson:"kind"`
	NodeID          string    `bson:"node_id"`
	Published       bool      `bson:"published"`
	StatusIDs       []string  `bson:"status_ids"`
	ItemTypes       []string  `bson:"item_types"`
	ItemPrefixes    []string  `bson:"item_prefixes"`
	FieldIDs        []string  `bson:"field_ids"`
	ShowDescription bool      `bson:"show_description"`
	ShowClosed      bool      `bson:"show_closed"`
	AcceptRequests  bool      `bson:"accept_requests"`
	AcceptComments  bool      `bson:"accept_comments"`
	RulesURL        string    `bson:"rules_url,omitempty"`
	ViewIDs         []string  `bson:"view_ids,omitempty"`
	UpdatedAt       time.Time `bson:"updated_at"`
}

// PortalPublicationRepository stores the publication settings of the portal.
type PortalPublicationRepository struct {
	collection *safeCollection
}

func portalPublicationIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "kind", Value: 1}, {Key: "node_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

func NewPortalPublicationRepository(db *Database) *PortalPublicationRepository {
	return &PortalPublicationRepository{collection: db.DB.Collection(portalPublicationsCollection)}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}

func portalPublicationToDTO(owner string, value portal.Publication) portalPublicationDTO {
	return portalPublicationDTO{
		OwnerID:   owner,
		Kind:      string(value.Kind),
		NodeID:    value.ID,
		Published: value.Published,
		StatusIDs: nonNil(
			value.StatusIDs,
		),
		ItemTypes:       nonNil(value.ItemTypes),
		ItemPrefixes:    nonNil(value.ItemPrefixes),
		FieldIDs:        nonNil(value.FieldIDs),
		ShowDescription: value.ShowDescription,
		ShowClosed:      value.ShowClosed,
		AcceptRequests:  value.AcceptRequests,
		AcceptComments:  value.AcceptComments,
		RulesURL:        value.RulesURL,
		ViewIDs:         value.ViewIDs,
		UpdatedAt:       value.UpdatedAt,
	}
}

func portalPublicationFromDTO(dto portalPublicationDTO) portal.Publication {
	return portal.Publication{
		Kind:      portal.NodeKind(dto.Kind),
		ID:        dto.NodeID,
		Published: dto.Published,
		StatusIDs: nonNil(
			dto.StatusIDs,
		),
		ItemTypes:       nonNil(dto.ItemTypes),
		ItemPrefixes:    nonNil(dto.ItemPrefixes),
		FieldIDs:        nonNil(dto.FieldIDs),
		ShowDescription: dto.ShowDescription,
		ShowClosed:      dto.ShowClosed,
		AcceptRequests:  dto.AcceptRequests,
		AcceptComments:  dto.AcceptComments,
		RulesURL:        dto.RulesURL,
		ViewIDs:         nonNil(dto.ViewIDs),
		UpdatedAt:       dto.UpdatedAt,
	}
}

func (r *PortalPublicationRepository) ListPublications(
	ctx context.Context,
	owner string,
) ([]portal.Publication, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(ctx, bson.M{"owner_id": owner})
	if err != nil {
		return nil, mapError(err)
	}

	var dtos []portalPublicationDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, mapError(err)
	}

	out := make([]portal.Publication, 0, len(dtos))
	for _, dto := range dtos {
		out = append(out, portalPublicationFromDTO(dto))
	}

	return out, nil
}

func (r *PortalPublicationRepository) SavePublication(
	ctx context.Context,
	owner string,
	value portal.Publication,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	dto := portalPublicationToDTO(owner, value)
	filter := bson.M{"owner_id": owner, "kind": dto.Kind, "node_id": dto.NodeID}

	_, err := r.collection.ReplaceOne(ctx, filter, dto, options.Replace().SetUpsert(true))

	return mapError(err)
}

func (r *PortalPublicationRepository) DeletePublication(
	ctx context.Context,
	owner string,
	kind portal.NodeKind,
	id string,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.DeleteOne(ctx, bson.M{"owner_id": owner, "kind": string(kind), "node_id": id})

	return mapError(err)
}
