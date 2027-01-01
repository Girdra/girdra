package mongo

import (
	"context"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *ProductivityRepository) CreateFieldDefinition(ctx context.Context, v productivity.FieldDefinition) error {
	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, v.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"field",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.fields.InsertOne(transactionCtx, fieldDTO(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetFieldDefinition(
	ctx context.Context,
	owner, id string,
) (productivity.FieldDefinition, error) {
	var d fieldDefinitionDTO

	err := r.fields.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if err != nil {
		return productivity.FieldDefinition{}, mapError(err)
	}

	return fieldFromDTO(d), nil
}

//nolint:dupl
func (r *ProductivityRepository) ListFieldDefinitions(
	ctx context.Context,
	owner, listID string,
	f productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	filter := bson.M{"owner_id": owner, "list_id": listID}

	if f.Archived != nil {
		if *f.Archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		} else {
			filter["archived_at"] = nil
		}
	}

	cur, err := r.fields.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var ds []fieldDefinitionDTO
	if err = cur.All(ctx, &ds); err != nil {
		return nil, err
	}

	out := make([]productivity.FieldDefinition, len(ds))
	for i := range ds {
		out[i] = fieldFromDTO(ds[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateFieldDefinition(ctx context.Context, v productivity.FieldDefinition) error {
	workspaceID, err := r.itemWorkspace(ctx, v.OwnerID, v.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		workspaceID,
		"field",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			res, replaceErr := r.fields.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				fieldDTO(v),
			)
			if replaceErr != nil {
				return mapError(replaceErr)
			}

			if res.MatchedCount == 0 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}

func fieldDTO(v productivity.FieldDefinition) fieldDefinitionDTO {
	return fieldDefinitionDTO{
		v.ID,
		v.ListID,
		v.OwnerID,
		v.Name,
		v.Type,
		v.Order,
		convertBSONModel[*productivity.CustomValue, *customValueDTO](v.Default),
		v.Validation,
		v.Options,
		v.Provenance,
		v.Version,
		v.ArchivedAt,
		utcPtr(v.CreatedAt),
		utcPtr(v.UpdatedAt),
	}
}

func fieldFromDTO(v fieldDefinitionDTO) productivity.FieldDefinition {
	return productivity.FieldDefinition{
		ID:         v.ID,
		ListID:     v.ListID,
		OwnerID:    v.OwnerID,
		Name:       v.Name,
		Type:       v.Type,
		Order:      v.Order,
		Default:    convertBSONModel[*customValueDTO, *productivity.CustomValue](v.Default),
		Validation: v.Validation,
		Options:    v.Options,
		Provenance: v.Provenance,
		Version:    v.Version,
		Archive:    domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:  utc(v.CreatedAt),
		UpdatedAt:  utc(v.UpdatedAt),
	}
}
