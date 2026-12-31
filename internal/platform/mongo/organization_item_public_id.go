package mongo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const organizationItemPublicIDSequenceCollection = "organization_item_public_id_sequences"

type organizationItemPublicIDSequence struct {
	OwnerID string `bson:"_id"`
	Last    int64  `bson:"last"`
}

func (d *Database) nextOrganizationItemPublicID(ctx context.Context, owner string) (string, error) {
	first, err := d.nextOrganizationItemPublicIDRange(ctx, owner, 1)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("HS-%d", first), nil
}

// HS keeps the historical sequence key (owner alone). Other prefixes have
// separate keys, scoped by owner, in the same atomic Mongo collection.
func itemPrefixSequenceKey(owner, prefix string) string {
	if prefix == productivity.DefaultItemPrefix {
		return owner
	}

	return "prefix:" + owner + ":" + prefix
}

func (r *ProductivityRepository) CreateItemPrefix(ctx context.Context, owner, prefix string) error {
	if err := productivity.ValidateItemPrefix(prefix); err != nil {
		return err
	}

	if prefix == productivity.DefaultItemPrefix {
		return nil
	}

	_, err := r.db.DB.Collection(organizationItemPublicIDSequenceCollection).UpdateOne(
		ctx, bson.M{"_id": itemPrefixSequenceKey(owner, prefix)},
		bson.M{"$setOnInsert": bson.M{"owner_id": owner, "prefix": prefix, "last": int64(0)}},
		options.UpdateOne().SetUpsert(true),
	)
	if mongo.IsDuplicateKeyError(err) {
		// Concurrent create-if-absent attempts can race on the _id upsert.
		// Never reset a sequence that may have already been incremented.
		exists, lookupErr := r.HasItemPrefix(ctx, owner, prefix)
		if lookupErr == nil && exists {
			return nil
		}
	}

	return mapError(err)
}

func (r *ProductivityRepository) HasItemPrefix(ctx context.Context, owner, prefix string) (bool, error) {
	if prefix == productivity.DefaultItemPrefix {
		return true, nil
	}

	err := r.db.DB.Collection(organizationItemPublicIDSequenceCollection).FindOne(
		ctx, bson.M{"_id": itemPrefixSequenceKey(owner, prefix), "owner_id": owner, "prefix": prefix},
	).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}

	return err == nil, mapError(err)
}

func (r *ProductivityRepository) ListItemPrefixes(ctx context.Context, owner string) ([]string, error) {
	cursor, err := r.db.DB.Collection(organizationItemPublicIDSequenceCollection).Find(
		ctx, bson.M{"owner_id": owner, "prefix": bson.M{"$type": "string"}},
		options.Find().SetSort(bson.D{{Key: "prefix", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	out := []string{productivity.DefaultItemPrefix}

	for cursor.Next(ctx) {
		var row struct {
			Prefix string `bson:"prefix"`
		}
		if err = cursor.Decode(&row); err != nil {
			return nil, mapError(err)
		}

		if row.Prefix != productivity.DefaultItemPrefix {
			out = append(out, row.Prefix)
		}
	}

	return out, mapError(cursor.Err())
}

func (r *ProductivityRepository) NextItemPublicIDForPrefix(ctx context.Context, owner, prefix string) (string, error) {
	if err := productivity.ValidateItemPrefix(prefix); err != nil {
		return "", err
	}

	if prefix != productivity.DefaultItemPrefix {
		exists, err := r.HasItemPrefix(ctx, owner, prefix)
		if err != nil {
			return "", err
		}

		if !exists {
			return "", fmt.Errorf("%w: préfixe non configuré", domain.ErrInvalid)
		}
	}

	first, err := r.db.nextOrganizationItemPublicIDRange(ctx, itemPrefixSequenceKey(owner, prefix), 1)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s-%d", prefix, first), nil
}

func (d *Database) nextOrganizationItemPublicIDRange(
	ctx context.Context,
	owner string,
	count int64,
) (int64, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" || count < 1 {
		return 0, fmt.Errorf(
			"%w: propriétaire et quantité requis pour générer des identifiants d’item",
			domain.ErrInvalid,
		)
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	collection := d.DB.Collection(organizationItemPublicIDSequenceCollection)

	var (
		sequence organizationItemPublicIDSequence
		err      error
	)
	for range 3 {
		err = collection.FindOneAndUpdate(
			ctx,
			bson.M{"_id": owner},
			bson.M{"$inc": bson.M{"last": count}},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&sequence)
		if err == nil || !mongo.IsDuplicateKeyError(err) {
			break
		}
	}

	if err != nil {
		return 0, mapError(err)
	}

	if sequence.Last < count {
		return 0, fmt.Errorf("identifiant public d’item généré invalide")
	}

	return sequence.Last - count + 1, nil
}

func (d *Database) itemPrefixForList(ctx context.Context, owner, listID string) (string, error) {
	var list struct {
		Prefix string `bson:"item_prefix"`
	}

	err := d.DB.Collection("organization_lists").FindOne(ctx,
		bson.M{"owner_id": owner, "id": listID},
	).Decode(&list)
	// Some canonical writers precede their list projection. Preserve their
	// historical HS allocation until that list exists.
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return "", mapError(err)
	}

	if list.Prefix == "" {
		return productivity.DefaultItemPrefix, nil
	}

	return list.Prefix, nil
}

func (r *ProductivityRepository) NextItemPublicID(ctx context.Context, owner string) (string, error) {
	return r.db.nextOrganizationItemPublicID(ctx, owner)
}
