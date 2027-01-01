package mongo

import (
	"cmp"
	"context"
	"errors"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type AttachmentRepository struct{ collection *mongo.Collection }

func NewAttachmentRepository(db *Database) *AttachmentRepository {
	return &AttachmentRepository{collection: db.DB.Collection("attachments")}
}

func (r *AttachmentRepository) Create(
	ctx context.Context,
	value attachment.Attachment,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	_, err := r.collection.InsertOne(ctx, toAttachmentDTO(value))

	return mapError(err)
}

func (r *AttachmentRepository) Update(
	ctx context.Context,
	value attachment.Attachment,
) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{"id": value.ID, "version": value.Version - 1},
		toAttachmentDTO(value),
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *AttachmentRepository) Get(
	ctx context.Context,
	id string,
) (attachment.Attachment, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto attachmentDTO
	if err := r.collection.FindOne(ctx, bson.M{"id": id}).Decode(&dto); err != nil {
		return attachment.Attachment{}, mapError(err)
	}

	return fromAttachmentDTO(dto), nil
}

func (r *AttachmentRepository) List(
	ctx context.Context,
	owner attachment.Owner,
) ([]attachment.Attachment, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := attachmentOwnerFilter(owner)

	cursor, err := r.collection.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cursor.Close(ctx) }()

	var dtos []attachmentDTO
	if err = cursor.All(ctx, &dtos); err != nil {
		return nil, err
	}

	result := make([]attachment.Attachment, len(dtos))
	for i, dto := range dtos {
		result[i] = fromAttachmentDTO(dto)
	}

	return result, nil
}

// LatestKey returns the storage key of the newest attachment held by a backend,
// archived ones included, or an empty string when the backend holds none.
func (r *AttachmentRepository) LatestKey(ctx context.Context, backend string) (string, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := bson.M{"storage_backend": backend}
	if backend == document.BackendS3 {
		// null also matches the attachments written before the field existed.
		filter["storage_backend"] = bson.M{"$in": bson.A{backend, nil}}
	}

	var dto attachmentDTO

	err := r.collection.FindOne(
		ctx,
		filter,
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	).Decode(&dto)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}

	return dto.ObjectKey, mapError(err)
}

func attachmentOwnerFilter(owner attachment.Owner) bson.M {
	filter := bson.M{"owner_type": owner.Type}
	if owner.Type == attachment.OwnerItem {
		filter["item_id"] = owner.ItemID
	}

	return filter
}

func (r *AttachmentRepository) CountActiveByItemIDs(
	ctx context.Context,
	ownerID string,
	itemIDs []string,
) (map[string]int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{
			"owner_id":    ownerID,
			"owner_type":  attachment.OwnerItem,
			"item_id":     bson.M{"$in": itemIDs},
			"archived_at": bson.M{"$exists": false},
		}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$item_id",
			"count": bson.M{"$sum": 1},
		}}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	type itemAttachmentCount struct {
		ItemID string `bson:"_id"`
		Count  int    `bson:"count"`
	}

	var counts []itemAttachmentCount
	if err = cursor.All(ctx, &counts); err != nil {
		return nil, mapError(err)
	}

	result := make(map[string]int, len(counts))
	for _, count := range counts {
		result[count.ItemID] = count.Count
	}

	return result, nil
}

func toAttachmentDTO(value attachment.Attachment) attachmentDTO {
	return attachmentDTO{
		ID:               value.ID,
		OwnerID:          value.OwnerID,
		OwnerType:        value.Owner.Type,
		ItemID:           value.Owner.ItemID,
		StorageBackend:   value.Backend,
		ObjectKey:        value.ObjectKey,
		OriginalFilename: value.OriginalFilename,
		ContentType:      value.ContentType,
		SizeBytes:        value.SizeBytes,
		SHA256:           value.SHA256,
		Version:          value.Version,
		ArchivedAt:       value.ArchivedAt,
		CreatedAt:        value.CreatedAt.UTC(),
		UpdatedAt:        value.UpdatedAt.UTC(),
	}
}

func fromAttachmentDTO(value attachmentDTO) attachment.Attachment {
	return attachment.Attachment{
		ID:      value.ID,
		OwnerID: value.OwnerID,
		Owner: attachment.Owner{
			Type:   value.OwnerType,
			ItemID: value.ItemID,
		},
		Backend:          cmp.Or(value.StorageBackend, document.BackendS3),
		ObjectKey:        value.ObjectKey,
		OriginalFilename: value.OriginalFilename,
		ContentType:      value.ContentType,
		SizeBytes:        value.SizeBytes,
		SHA256:           value.SHA256,
		Version:          value.Version,
		ArchivedAt:       value.ArchivedAt,
		CreatedAt:        value.CreatedAt.UTC(),
		UpdatedAt:        value.UpdatedAt.UTC(),
	}
}
