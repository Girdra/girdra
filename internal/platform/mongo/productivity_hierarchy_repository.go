package mongo

import (
	"context"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	organizationSpacesCollection  = "organization_spaces"
	organizationFoldersCollection = "organization_folders"
)

func archivedFilter(filter bson.M, f productivity.OrganizationFilter) bson.M {
	if f.Archived == nil {
		return filter
	}

	if *f.Archived {
		filter["archived_at"] = bson.M{"$ne": nil}
	} else {
		filter["archived_at"] = nil
	}

	return filter
}

func (r *ProductivityRepository) CreateSpace(ctx context.Context, v productivity.Space) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.ID,
		"space",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.spaces.InsertOne(transactionCtx, spaceToDTO(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetSpace(ctx context.Context, owner, id string) (productivity.Space, error) {
	var d spaceDTO

	if err := r.spaces.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d); err != nil {
		return productivity.Space{}, mapError(err)
	}

	return spaceFromDTO(d), nil
}

func (r *ProductivityRepository) ListSpaces(
	ctx context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.Space, error) {
	cur, err := r.spaces.Find(
		ctx,
		archivedFilter(bson.M{"owner_id": owner}, f),
		options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "created_at", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var ds []spaceDTO
	if err = cur.All(ctx, &ds); err != nil {
		return nil, err
	}

	out := make([]productivity.Space, len(ds))
	for i := range ds {
		out[i] = spaceFromDTO(ds[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateSpace(ctx context.Context, v productivity.Space) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.ID,
		"space",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			res, replaceErr := r.spaces.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				spaceToDTO(v),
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

func (r *ProductivityRepository) CreateFolder(ctx context.Context, v productivity.Folder) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.SpaceID,
		"folder",
		v.ID,
		v.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			_, insertErr := r.folders.InsertOne(transactionCtx, folderToDTO(v))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) GetFolder(ctx context.Context, owner, id string) (productivity.Folder, error) {
	var d folderDTO

	if err := r.folders.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d); err != nil {
		return productivity.Folder{}, mapError(err)
	}

	return folderFromDTO(d), nil
}

func (r *ProductivityRepository) ListFolders(
	ctx context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.Folder, error) {
	cur, err := r.folders.Find(
		ctx,
		archivedFilter(bson.M{"owner_id": owner}, f),
		options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "created_at", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var ds []folderDTO
	if err = cur.All(ctx, &ds); err != nil {
		return nil, err
	}

	out := make([]productivity.Folder, len(ds))
	for i := range ds {
		out[i] = folderFromDTO(ds[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateFolder(ctx context.Context, v productivity.Folder) error {
	_, err := r.syncJournal.Mutate(
		ctx,
		v.OwnerID,
		v.SpaceID,
		"folder",
		v.ID,
		v.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			res, replaceErr := r.folders.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
				folderToDTO(v),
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

func (r *ProductivityRepository) MoveFolder(ctx context.Context, v productivity.Folder) error {
	res, err := r.folders.ReplaceOne(
		ctx, bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1}, folderToDTO(v),
	)
	if err != nil {
		return mapError(err)
	}

	if res.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *ProductivityRepository) MoveFolderWithLists(
	ctx context.Context,
	folder productivity.Folder,
) error {
	return r.db.withTransaction(ctx, func(transactionCtx context.Context) error {
		res, err := r.folders.ReplaceOne(
			transactionCtx,
			bson.M{"owner_id": folder.OwnerID, "id": folder.ID, "version": folder.Version - 1},
			folderToDTO(folder),
		)
		if err != nil {
			return mapError(err)
		}

		if res.MatchedCount == 0 {
			return domain.ErrConflict
		}

		cursor, err := r.organizationLists.Find(
			transactionCtx,
			bson.M{"owner_id": folder.OwnerID, "folder_id": folder.ID},
			options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}),
		)
		if err != nil {
			return mapError(err)
		}
		defer func() { _ = cursor.Close(transactionCtx) }()

		var lists []organizationListDTO
		if err := cursor.All(transactionCtx, &lists); err != nil {
			return mapError(err)
		}

		for index, list := range lists {
			update := bson.M{
				"$set": bson.M{
					"space_id":   folder.SpaceID,
					"folder_id":  folder.ID,
					"order":      index + 1,
					"updated_at": folder.UpdatedAt,
				},
				"$inc": bson.M{"version": 1},
			}

			result, err := r.organizationLists.UpdateOne(
				transactionCtx,
				bson.M{
					"owner_id":  folder.OwnerID,
					"id":        list.ID,
					"folder_id": folder.ID,
					"version":   list.Version,
				},
				update,
			)
			if err != nil {
				return mapError(err)
			}

			if result.MatchedCount == 0 {
				return domain.ErrConflict
			}
		}

		return nil
	})
}

func spaceToDTO(v productivity.Space) spaceDTO {
	return spaceDTO{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, Description: v.Description, Icon: v.Icon,
		Color: v.Color, Order: v.Order, ItemOpenMode: v.ItemOpenMode, Slug: v.Slug, Provenance: v.Provenance,
		Version:    v.Version,
		ArchivedAt: v.ArchivedAt, CreatedAt: utcPtr(v.CreatedAt), UpdatedAt: utcPtr(v.UpdatedAt),
	}
}

func spaceFromDTO(v spaceDTO) productivity.Space {
	return productivity.Space{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, Description: v.Description, Icon: v.Icon,
		Color: v.Color, Order: v.Order, ItemOpenMode: productivity.NormalizeItemOpenMode(v.ItemOpenMode),
		Slug: v.Slug, Provenance: v.Provenance, Version: v.Version,
		Archive:   domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt: utc(v.CreatedAt), UpdatedAt: utc(v.UpdatedAt),
	}
}

func folderToDTO(v productivity.Folder) folderDTO {
	return folderDTO{
		ID: v.ID, OwnerID: v.OwnerID, SpaceID: v.SpaceID, Name: v.Name, Icon: v.Icon, Color: v.Color,
		Order: v.Order, Slug: v.Slug, Provenance: v.Provenance, Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: utcPtr(v.CreatedAt), UpdatedAt: utcPtr(v.UpdatedAt),
	}
}

func folderFromDTO(v folderDTO) productivity.Folder {
	return productivity.Folder{
		ID: v.ID, OwnerID: v.OwnerID, SpaceID: v.SpaceID, Name: v.Name, Icon: v.Icon, Color: v.Color,
		Order: v.Order, Slug: v.Slug, Provenance: v.Provenance, Version: v.Version,
		Archive:   domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt: utc(v.CreatedAt), UpdatedAt: utc(v.UpdatedAt),
	}
}
