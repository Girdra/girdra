package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type itemLinkDTO struct {
	ID           string                         `bson:"id"`
	OwnerID      string                         `bson:"owner_id"`
	ItemID       string                         `bson:"item_id"`
	TargetItemID string                         `bson:"target_item_id,omitempty"`
	ItemTitle    string                         `bson:"item_title,omitempty"`
	TargetTitle  string                         `bson:"target_title,omitempty"`
	Kind         string                         `bson:"kind"`
	URL          string                         `bson:"url,omitempty"`
	Title        string                         `bson:"title,omitempty"`
	Version      uint64                         `bson:"version"`
	ArchivedAt   *time.Time                     `bson:"archived_at,omitempty"`
	CreatedAt    time.Time                      `bson:"created_at"`
	UpdatedAt    time.Time                      `bson:"updated_at"`
	History      []productivity.ItemLinkHistory `bson:"history,omitempty"`
}

func itemLinkDocument(value productivity.ItemLink) itemLinkDTO {
	return itemLinkDTO{
		ID: value.ID, OwnerID: value.OwnerID, ItemID: value.ItemID,
		TargetItemID: value.TargetItemID, ItemTitle: value.ItemTitle, TargetTitle: value.TargetTitle,
		Kind: string(value.Kind), URL: value.URL,
		Title: value.Title, Version: value.Version, ArchivedAt: value.ArchivedAt,
		CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt, History: value.History,
	}
}

// ensureItemLinkGraphLock creates a technical owner-scoped serialization
// document. Competing transactions increment the same document, so MongoDB
// retries a losing transaction before its cycle check can become stale.
func (r *ProductivityRepository) ensureItemLinkGraphLock(ctx context.Context, owner string) error {
	_, err := r.itemLinkGraphLocks.UpdateOne(
		ctx,
		bson.M{"_id": owner},
		bson.M{"$setOnInsert": bson.M{"owner_id": owner, "revision": int64(0)}},
		options.UpdateOne().SetUpsert(true),
	)
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}

	return mapError(err)
}

func (value itemLinkDTO) itemLink() productivity.ItemLink {
	return productivity.ItemLink{
		ID: value.ID, OwnerID: value.OwnerID, ItemID: value.ItemID,
		TargetItemID: value.TargetItemID, ItemTitle: value.ItemTitle, TargetTitle: value.TargetTitle,
		Kind: productivity.ItemLinkKind(value.Kind),
		URL:  value.URL, Title: value.Title, Version: value.Version,
		ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
		History: value.History,
	}
}

func (r *ProductivityRepository) CreateItemLink(ctx context.Context, value productivity.ItemLink) error {
	return r.createItemLink(ctx, value, nil)
}

func (r *ProductivityRepository) CreateItemLinkWithCycleCheck(
	ctx context.Context,
	value productivity.ItemLink,
	validate func(context.Context) error,
) error {
	if validate == nil {
		return domain.ErrInvalid
	}

	return r.createItemLink(ctx, value, validate)
}

func (r *ProductivityRepository) GetItemLink(
	ctx context.Context, owner, id string,
) (productivity.ItemLink, error) {
	var value itemLinkDTO
	if err := r.itemLinks.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&value); err != nil {
		return productivity.ItemLink{}, mapError(err)
	}

	return value.itemLink(), nil
}

func (r *ProductivityRepository) ListItemLinks(
	ctx context.Context, owner, itemID string,
) ([]productivity.ItemLink, error) {
	cursor, err := r.itemLinks.Find(ctx, bson.M{
		"owner_id": owner, "archived_at": nil,
		"$or": bson.A{bson.M{"item_id": itemID}, bson.M{"target_item_id": itemID}},
	}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "id", Value: 1}}))
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	links := make([]productivity.ItemLink, 0)

	for cursor.Next(ctx) {
		var value itemLinkDTO
		if err = cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		link := value.itemLink()
		if link.ItemID != itemID {
			link.Inverse = true
			link.ItemID, link.TargetItemID = itemID, value.ItemID
		}

		links = append(links, link)
	}

	return links, mapError(cursor.Err())
}

func (r *ProductivityRepository) ListItemLinkHistory(
	ctx context.Context, owner, itemID string,
) ([]productivity.ItemLinkHistory, error) {
	cursor, err := r.itemLinks.Find(ctx, bson.M{
		"owner_id": owner,
		"$or":      bson.A{bson.M{"item_id": itemID}, bson.M{"target_item_id": itemID}},
	}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "id", Value: 1}}))
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	history := make([]productivity.ItemLinkHistory, 0)

	for cursor.Next(ctx) {
		var value itemLinkDTO
		if err = cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		history = append(history, value.History...)
	}

	return history, mapError(cursor.Err())
}

// ListItemLinksForItems reads the active canonical links touching any of the
// given items, in their stored orientation.
func (r *ProductivityRepository) ListItemLinksForItems(
	ctx context.Context, owner string, itemIDs []string,
) ([]productivity.ItemLink, error) {
	links := make([]productivity.ItemLink, 0)
	if len(itemIDs) == 0 {
		return links, nil
	}

	cursor, err := r.itemLinks.Find(ctx, bson.M{
		"owner_id": owner, "archived_at": nil, "kind": bson.M{"$ne": string(productivity.ItemLinkWeb)},
		"$or": bson.A{
			bson.M{"item_id": bson.M{"$in": itemIDs}},
			bson.M{"target_item_id": bson.M{"$in": itemIDs}},
		},
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	for cursor.Next(ctx) {
		var value itemLinkDTO
		if err = cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		links = append(links, value.itemLink())
	}

	return links, mapError(cursor.Err())
}

func (r *ProductivityRepository) ListBlockingItemLinks(
	ctx context.Context, owner string,
) ([]productivity.ItemLink, error) {
	cursor, err := r.itemLinks.Find(ctx, bson.M{
		"owner_id": owner, "kind": string(productivity.ItemLinkBlocks), "archived_at": nil,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	links := make([]productivity.ItemLink, 0)

	for cursor.Next(ctx) {
		var value itemLinkDTO
		if err = cursor.Decode(&value); err != nil {
			return nil, mapError(err)
		}

		links = append(links, value.itemLink())
	}

	return links, mapError(cursor.Err())
}

func (r *ProductivityRepository) UpdateItemLink(
	ctx context.Context, value productivity.ItemLink, expectedVersion uint64,
) error {
	return r.updateItemLink(ctx, value, expectedVersion, nil)
}

func (r *ProductivityRepository) UpdateItemLinkWithCycleCheck(
	ctx context.Context,
	value productivity.ItemLink,
	expectedVersion uint64,
	validate func(context.Context) error,
) error {
	if validate == nil {
		return domain.ErrInvalid
	}

	return r.updateItemLink(ctx, value, expectedVersion, validate)
}

func (r *ProductivityRepository) createItemLink(
	ctx context.Context,
	value productivity.ItemLink,
	validate func(context.Context) error,
) error {
	item, err := r.GetItem(ctx, value.OwnerID, value.ItemID)
	if err != nil {
		return err
	}

	if validate != nil {
		if err = r.ensureItemLinkGraphLock(ctx, value.OwnerID); err != nil {
			return err
		}
	}

	workspaceID, err := r.itemWorkspace(ctx, value.OwnerID, item.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		value.OwnerID,
		workspaceID,
		"item_link",
		value.ID,
		value.Version,
		"created",
		"",
		func(transactionCtx context.Context) error {
			if validate != nil {
				if _, lockErr := r.itemLinkGraphLocks.UpdateOne(
					transactionCtx,
					bson.M{"owner_id": value.OwnerID},
					bson.M{"$inc": bson.M{"revision": 1}},
				); lockErr != nil {
					return mapError(lockErr)
				}

				if checkErr := validate(transactionCtx); checkErr != nil {
					return checkErr
				}
			}

			_, insertErr := r.itemLinks.InsertOne(transactionCtx, itemLinkDocument(value))

			return mapError(insertErr)
		},
	)

	return err
}

func (r *ProductivityRepository) updateItemLink(
	ctx context.Context,
	value productivity.ItemLink,
	expectedVersion uint64,
	validate func(context.Context) error,
) error {
	item, err := r.GetItem(ctx, value.OwnerID, value.ItemID)
	if err != nil {
		return err
	}

	if validate != nil {
		if err = r.ensureItemLinkGraphLock(ctx, value.OwnerID); err != nil {
			return err
		}
	}

	workspaceID, err := r.itemWorkspace(ctx, value.OwnerID, item.ListID)
	if err != nil {
		return err
	}

	_, err = r.syncJournal.Mutate(
		ctx,
		value.OwnerID,
		workspaceID,
		"item_link",
		value.ID,
		value.Version,
		"updated",
		"",
		func(transactionCtx context.Context) error {
			if validate != nil {
				if _, lockErr := r.itemLinkGraphLocks.UpdateOne(
					transactionCtx,
					bson.M{"owner_id": value.OwnerID},
					bson.M{"$inc": bson.M{"revision": 1}},
				); lockErr != nil {
					return mapError(lockErr)
				}

				if checkErr := validate(transactionCtx); checkErr != nil {
					return checkErr
				}
			}

			result, replaceErr := r.itemLinks.ReplaceOne(
				transactionCtx,
				bson.M{"owner_id": value.OwnerID, "id": value.ID, "version": expectedVersion},
				itemLinkDocument(value),
			)
			if replaceErr != nil {
				return mapError(replaceErr)
			}

			if result.MatchedCount == 0 {
				return domain.ErrConflict
			}

			return nil
		},
	)

	return err
}
