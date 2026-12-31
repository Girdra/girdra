package mongo

import (
	"context"
	"errors"

	"girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	listDefaultsCollection = "organization_list_defaults"
	listDefaultsDocumentID = "instance"
)

type listDefaultsDTO struct {
	Statuses        []listStatusDTO `bson:"statuses"`
	PriorityOptions []string        `bson:"priority_options"`
}

// ListDefaults returns the defaults recorded for the instance. An instance
// without any uses the built-in ones.
func (r *ProductivityRepository) ListDefaults(ctx context.Context) (productivity.ListDefaults, error) {
	var document listDefaultsDTO

	err := r.db.DB.Collection(listDefaultsCollection).
		FindOne(ctx, bson.M{"_id": listDefaultsDocumentID}).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return productivity.ListDefaults{}, nil
	}

	if err != nil {
		return productivity.ListDefaults{}, mapError(err)
	}

	return productivity.ListDefaults{
		Statuses:        convertBSONModel[[]listStatusDTO, []productivity.ListStatus](document.Statuses),
		PriorityOptions: document.PriorityOptions,
	}, nil
}

// version42ListDefaults are the built-in values up to schema version 42. They
// were never stored: a list without statuses relied on the ones in the code,
// while its items hold their names. This is history, never to be edited.
func version42ListDefaults() listDefaultsDTO {
	return listDefaultsDTO{
		Statuses: []listStatusDTO{
			{ID: "default:todo", Name: "Non commencé", Color: "gray", Group: "active"},
			{ID: "default:doing", Name: "En cours", Color: "blue", Group: "active"},
			{ID: "default:done", Name: "Clôturé", Color: "green", Group: "closed"},
		},
		PriorityOptions: []string{"Urgente", "Haute", "Normale", "Basse"},
	}
}

// keepListDefaults writes the defaults of version 42 on the lists that relied
// on them, and records them for the next lists of the instance. Nothing visible
// changes, so neither versions nor dates move. Lists with their own values are
// left alone, which makes a second run harmless.
func (d *Database) keepListDefaults(ctx context.Context) error {
	lists := d.DB.Collection("organization_lists")
	previous := version42ListDefaults()

	count, err := lists.CountDocuments(ctx, bson.M{}, options.Count().SetLimit(1))
	if err != nil {
		return mapError(err)
	}

	// Without any list, no data uses the previous names.
	if count == 0 {
		return nil
	}

	if _, err = d.DB.Collection(listDefaultsCollection).UpdateOne(
		ctx,
		bson.M{"_id": listDefaultsDocumentID},
		bson.M{"$setOnInsert": previous},
		options.UpdateOne().SetUpsert(true),
	); err != nil {
		return mapError(err)
	}

	// {field: nil} matches both a missing field and a null one.
	if _, err = lists.UpdateMany(
		ctx,
		bson.M{
			"capability": bson.M{"$ne": productivity.ListCapabilityProjected},
			"$or":        bson.A{bson.M{"statuses": nil}, bson.M{"statuses": bson.M{"$size": 0}}},
		},
		bson.M{"$set": bson.M{"statuses": previous.Statuses}},
	); err != nil {
		return mapError(err)
	}

	_, err = lists.UpdateMany(
		ctx,
		bson.M{"$or": bson.A{bson.M{"priority_options": nil}, bson.M{"priority_options": bson.M{"$size": 0}}}},
		bson.M{"$set": bson.M{"priority_options": previous.PriorityOptions}},
	)

	return mapError(err)
}
