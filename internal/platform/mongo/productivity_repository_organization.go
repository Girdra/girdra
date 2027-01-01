package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *ProductivityRepository) touchFolder(
	ctx context.Context,
	owner, id, expectedSpace string,
	updatedAt time.Time,
) error {
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	result, err := r.folders.UpdateOne(
		ctx,
		bson.M{"owner_id": owner, "id": id, "space_id": expectedSpace},
		bson.M{"$set": bson.M{"updated_at": updatedAt.UTC()}},
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *ProductivityRepository) CreateOrganizationList(ctx context.Context, v productivity.OrganizationList) error {
	if v.FolderID == "" {
		_, err := r.organizationLists.InsertOne(ctx, organizationListToDTO(v))

		return mapError(err)
	}

	return r.db.withTransaction(ctx, func(transactionCtx context.Context) error {
		if err := r.touchFolder(transactionCtx, v.OwnerID, v.FolderID, v.SpaceID, v.UpdatedAt); err != nil {
			return err
		}

		_, err := r.organizationLists.InsertOne(transactionCtx, organizationListToDTO(v))

		return mapError(err)
	})
}

func (r *ProductivityRepository) GetOrganizationList(
	ctx context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	var d organizationListDTO

	err := r.organizationLists.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if err != nil {
		return productivity.OrganizationList{}, mapError(err)
	}

	return organizationListFromDTO(d), nil
}

func (r *ProductivityRepository) ListOrganizationLists(
	ctx context.Context,
	owner string,
	f productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	filter := bson.M{"$or": bson.A{bson.M{"owner_id": owner}, bson.M{"visibility": "shared", "shared_with": owner}}}
	if f.Domain != "" {
		filter["domain"] = f.Domain
	}

	if f.Archived != nil {
		if *f.Archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		} else {
			filter["archived_at"] = nil
		}
	}

	cur, err := r.organizationLists.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		return nil, err
	}

	defer func() { _ = cur.Close(ctx) }()

	var ds []organizationListDTO
	if err = cur.All(ctx, &ds); err != nil {
		return nil, err
	}

	out := make([]productivity.OrganizationList, len(ds))
	for i := range ds {
		out[i] = organizationListFromDTO(ds[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateOrganizationList(ctx context.Context, v productivity.OrganizationList) error {
	var current organizationListDTO
	if err := r.organizationLists.FindOne(
		ctx,
		bson.M{"owner_id": v.OwnerID, "id": v.ID},
	).Decode(&current); err != nil {
		return mapError(err)
	}

	replace := func(transactionCtx context.Context) error {
		if current.FolderID != "" {
			if v.FolderID == current.FolderID && v.SpaceID != current.SpaceID {
				return domain.ErrConflict
			}

			if err := r.touchFolder(
				transactionCtx,
				v.OwnerID,
				current.FolderID,
				current.SpaceID,
				v.UpdatedAt,
			); err != nil {
				return err
			}
		}

		if v.FolderID != "" && v.FolderID != current.FolderID {
			if err := r.touchFolder(
				transactionCtx,
				v.OwnerID,
				v.FolderID,
				v.SpaceID,
				v.UpdatedAt,
			); err != nil {
				return err
			}
		}

		res, err := r.organizationLists.ReplaceOne(
			transactionCtx,
			bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1},
			organizationListToDTO(v),
		)
		if err != nil {
			return mapError(err)
		}

		if res.MatchedCount == 0 {
			return domain.ErrConflict
		}

		return nil
	}

	if current.FolderID == "" && v.FolderID == "" {
		return replace(ctx)
	}

	return r.db.withTransaction(ctx, replace)
}

func organizationListToDTO(v productivity.OrganizationList) organizationListDTO {
	return organizationListDTO{
		ID:                         v.ID,
		OwnerID:                    v.OwnerID,
		Name:                       v.Name,
		Description:                v.Description,
		Domain:                     v.Domain,
		Icon:                       v.Icon,
		Color:                      v.Color,
		Visibility:                 v.Visibility,
		SharedWith:                 v.SharedWith,
		TagOptions:                 v.TagOptions,
		StandardPriorityDefault:    v.StandardPriorityDefault,
		PriorityName:               v.PriorityName,
		PriorityOptions:            v.PriorityOptions,
		StandardTagsDefault:        v.StandardTagsDefault,
		Commands:                   convertBSONModel[[]productivity.ListCommand, []listCommandDTO](v.Commands),
		Statuses:                   convertBSONModel[[]productivity.ListStatus, []listStatusDTO](v.Statuses),
		StatusSets:                 convertBSONModel[[]productivity.StatusSet, []statusSetDTO](v.StatusSets),
		SpaceID:                    v.SpaceID,
		FolderID:                   v.FolderID,
		Order:                      v.Order,
		MaxItemDepth:               v.MaxItemDepth,
		ItemPrefix:                 v.ItemPrefix,
		ItemOpenMode:               v.ItemOpenMode,
		PullRequestClosingStatusID: v.PullRequestClosingStatusID,
		Slug:                       v.Slug,
		Provenance:                 v.Provenance,
		Capability:                 v.Capability,
		Version:                    v.Version,
		ArchivedAt:                 v.ArchivedAt,
		CreatedAt:                  utcPtr(v.CreatedAt),
		UpdatedAt:                  utcPtr(v.UpdatedAt),
	}
}

func organizationListFromDTO(v organizationListDTO) productivity.OrganizationList {
	return productivity.OrganizationList{
		ID:                         v.ID,
		OwnerID:                    v.OwnerID,
		ItemPrefix:                 v.ItemPrefix,
		Name:                       v.Name,
		Description:                v.Description,
		Domain:                     v.Domain,
		Icon:                       v.Icon,
		Color:                      v.Color,
		Visibility:                 v.Visibility,
		SharedWith:                 v.SharedWith,
		TagOptions:                 v.TagOptions,
		StandardPriorityDefault:    v.StandardPriorityDefault,
		PriorityName:               v.PriorityName,
		PriorityOptions:            v.PriorityOptions,
		StandardTagsDefault:        v.StandardTagsDefault,
		Commands:                   convertBSONModel[[]listCommandDTO, []productivity.ListCommand](v.Commands),
		Statuses:                   convertBSONModel[[]listStatusDTO, []productivity.ListStatus](v.Statuses),
		StatusSets:                 convertBSONModel[[]statusSetDTO, []productivity.StatusSet](v.StatusSets),
		SpaceID:                    v.SpaceID,
		FolderID:                   v.FolderID,
		Order:                      v.Order,
		MaxItemDepth:               v.MaxItemDepth,
		ItemOpenMode:               v.ItemOpenMode,
		PullRequestClosingStatusID: v.PullRequestClosingStatusID,
		Slug:                       v.Slug,
		Provenance:                 v.Provenance,
		Capability:                 v.Capability,
		Version:                    v.Version,
		Archive:                    domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:                  utc(v.CreatedAt),
		UpdatedAt:                  utc(v.UpdatedAt),
	}
}
