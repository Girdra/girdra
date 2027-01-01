package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	driverMongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *ProductivityRepository) ReorderSpaces(
	ctx context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	return reorderHierarchyCollection(ctx, r.db, r.spaces, owner, targets)
}

func (r *ProductivityRepository) ReorderFolders(
	ctx context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	return reorderHierarchyCollection(ctx, r.db, r.folders, owner, targets)
}

func (r *ProductivityRepository) ReorderLists(
	ctx context.Context,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	return reorderHierarchyCollection(ctx, r.db, r.organizationLists, owner, targets)
}

func reorderHierarchyCollection(
	ctx context.Context,
	db *Database,
	collection *driverMongo.Collection,
	owner string,
	targets []productivity.HierarchyOrderTarget,
) error {
	models := make([]driverMongo.WriteModel, len(targets))

	now := time.Now().UTC()
	for index, target := range targets {
		models[index] = driverMongo.NewUpdateOneModel().
			SetFilter(bson.M{
				"owner_id": owner, "id": target.ID, "version": target.Version, "archived_at": nil,
			}).
			SetUpdate(bson.M{
				"$set": bson.M{"order": target.Order, "updated_at": now},
				"$inc": bson.M{"version": 1},
			})
	}

	return db.withTransaction(ctx, func(transactionCtx context.Context) error {
		result, err := collection.BulkWrite(
			transactionCtx, models, options.BulkWrite().SetOrdered(true),
		)
		if err != nil {
			return mapError(err)
		}

		if result.MatchedCount != int64(len(targets)) {
			return domain.ErrConflict
		}

		return nil
	})
}
