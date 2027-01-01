package mongo

import (
	"context"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/option"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type OptionRepository struct{ collection *mongo.Collection }

func NewOptionRepository(db *Database) *OptionRepository {
	return &OptionRepository{db.DB.Collection("organization_options")}
}

func (r *OptionRepository) Create(
	ctx context.Context,
	value option.Option,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	owner, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return err
	}

	_, err = r.collection.InsertOne(ctx, optionDTOWithOwner(value, owner))

	return mapError(err)
}

func (r *OptionRepository) Update(
	ctx context.Context,
	value option.Option,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	owner, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return err
	}

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{"owner_id": owner, "id": value.ID, "version": value.Version - 1},
		optionDTOWithOwner(value, owner),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *OptionRepository) Get(
	ctx context.Context,
	id string,
) (option.Option, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	owner, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return option.Option{}, err
	}

	var dto optionDTO
	if err := r.collection.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&dto); err != nil {
		return option.Option{}, mapError(err)
	}

	return fromOptionDTO(dto), nil
}

func (r *OptionRepository) List(
	ctx context.Context,
	f option.Filter,
) ([]option.Option, error) {
	owner, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return nil, err
	}

	filter := bson.M{"owner_id": owner}
	if f.Type != "" {
		filter["type"] = f.Type
	}

	if f.Active != nil {
		filter["active"] = *f.Active
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.collection.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cursor.Close(ctx) }()

	var dtos []optionDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, err
	}

	out := make([]option.Option, len(dtos))
	for i, v := range dtos {
		out[i] = fromOptionDTO(v)
	}

	return out, nil
}

func optionDTOWithOwner(v option.Option, owner string) optionDTO {
	dto := toOptionDTO(v)
	dto.OwnerID = owner

	return dto
}

func toOptionDTO(v option.Option) optionDTO {
	return optionDTO{
		ID:         v.ID,
		Type:       v.Type,
		Label:      v.Label,
		Order:      v.Order,
		Active:     v.Active,
		Version:    v.Version,
		ArchivedAt: v.ArchivedAt,
		CreatedAt:  v.CreatedAt.UTC(),
		UpdatedAt:  v.UpdatedAt.UTC(),
	}
}

func fromOptionDTO(v optionDTO) option.Option {
	return option.Option{
		ID:         v.ID,
		Type:       v.Type,
		Label:      v.Label,
		Order:      v.Order,
		Active:     v.Active,
		Version:    v.Version,
		ArchivedAt: v.ArchivedAt,
		CreatedAt:  v.CreatedAt.UTC(),
		UpdatedAt:  v.UpdatedAt.UTC(),
	}
}
