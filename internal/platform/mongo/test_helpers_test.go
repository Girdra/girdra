package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func decodeBSONValue(value any, target any) error {
	encoded, err := bson.Marshal(bson.M{"value": value})
	if err != nil {
		return err
	}

	return bson.Raw(encoded).Lookup("value").Unmarshal(target)
}

func collectionExists(ctx context.Context, db *mongo.Database, name string) (bool, error) {
	names, err := db.ListCollectionNames(ctx, bson.M{"name": name})

	return len(names) == 1, err
}
