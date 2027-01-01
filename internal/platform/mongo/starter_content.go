package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/starter"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// starterTimeout covers a whole installation, and the wait for another one.
const starterTimeout = 30 * time.Second

type starterStateDTO struct {
	SpaceID       string                 `bson:"space_id,omitempty"`
	ListID        string                 `bson:"list_id,omitempty"`
	SampleAddedAt *time.Time             `bson:"sample_added_at,omitempty"`
	SampleItems   []starterSampleItemDTO `bson:"sample_items,omitempty"`
}

type starterSampleItemDTO struct {
	ID      string `bson:"id"`
	Version uint64 `bson:"version"`
}

// StarterRepository keeps one document per owner in starter_content.
type StarterRepository struct{ db *Database }

// NewStarterRepository returns the repository.
func NewStarterRepository(db *Database) *StarterRepository { return &StarterRepository{db: db} }

func (r *StarterRepository) collection() *mongo.Collection {
	return r.db.DB.Collection("starter_content")
}

// Get reads the state of an owner, empty when nothing was installed.
func (r *StarterRepository) Get(ctx context.Context, owner string) (starter.State, error) {
	var document starterStateDTO

	err := mapError(r.collection().FindOne(ctx, bson.M{"_id": owner}).Decode(&document))
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return starter.State{}, err
	}

	return document.state(), nil
}

// Update writes the document of the owner first: the transaction holds it until
// the end, and a concurrent one starts again after it.
func (r *StarterRepository) Update(
	ctx context.Context,
	owner string,
	change func(context.Context, starter.State) (starter.State, error),
) error {
	return r.db.withTransactionTimeout(ctx, starterTimeout, func(ctx context.Context) error {
		var document starterStateDTO

		if err := r.collection().FindOneAndUpdate(
			ctx, bson.M{"_id": owner}, bson.M{"$inc": bson.M{"revision": 1}},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&document); err != nil {
			return err
		}

		state, err := change(ctx, document.state())
		if err != nil {
			return err
		}

		items := make([]starterSampleItemDTO, len(state.SampleItems))
		for i, item := range state.SampleItems {
			items[i] = starterSampleItemDTO(item)
		}

		_, err = r.collection().UpdateOne(ctx, bson.M{"_id": owner}, bson.M{"$set": bson.M{
			"space_id": state.SpaceID, "list_id": state.ListID,
			"sample_added_at": state.SampleAddedAt, "sample_items": items,
		}})

		return mapError(err)
	})
}

// ItemHasAdditions counts archived additions too: they can be restored.
func (r *StarterRepository) ItemHasAdditions(ctx context.Context, owner, itemID string) (bool, error) {
	for collection, filter := range map[string]bson.M{
		"organization_item_comments": {"owner_id": owner, "item_id": itemID},
		"organization_item_links": {
			"owner_id": owner, "$or": bson.A{bson.M{"item_id": itemID}, bson.M{"target_item_id": itemID}},
		},
		"github_issue_links": {"owner_id": owner, "item_id": itemID},
		"attachments":        {"item_id": itemID},
		"recurrence_rules":   {"ownerid": owner, "$or": bson.A{bson.M{"itemid": itemID}, bson.M{"targetid": itemID}}},
	} {
		count, err := r.db.DB.Collection(collection).CountDocuments(ctx, filter, options.Count().SetLimit(1))
		if err != nil {
			return false, mapError(err)
		}

		if count > 0 {
			return true, nil
		}
	}

	return false, nil
}

func (d starterStateDTO) state() starter.State {
	items := make([]starter.SampleItem, len(d.SampleItems))
	for i, item := range d.SampleItems {
		items[i] = starter.SampleItem(item)
	}

	return starter.State{
		SpaceID: d.SpaceID, ListID: d.ListID, SampleAddedAt: d.SampleAddedAt, SampleItems: items,
	}
}
