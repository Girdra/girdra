package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// dropSearchIndexesOfAnotherLanguage removes the text indexes built for one
// language. The normal start-up creates them again, right after the migrations,
// with searchLanguage. An index that is missing or already neutral is left alone.
func (d *Database) dropSearchIndexesOfAnotherLanguage(ctx context.Context) error {
	for collection, name := range map[string]string{
		"organization_items":         itemContentTextIndexName,
		"organization_item_comments": itemCommentTextIndexName,
		"attachments":                attachmentTextIndexName,
	} {
		indexes := d.DB.Collection(collection).Indexes()

		cursor, err := indexes.List(ctx)
		if err != nil {
			return mapError(err)
		}

		var specifications []struct {
			Name     string `bson:"name"`
			Language string `bson:"default_language"`
		}
		if err = cursor.All(ctx, &specifications); err != nil {
			return mapError(err)
		}

		for _, specification := range specifications {
			if specification.Name != name || specification.Language == searchLanguage {
				continue
			}

			if err = d.DB.RunCommand(ctx, bson.D{
				{Key: "dropIndexes", Value: collection}, {Key: "index", Value: name},
			}).Err(); err != nil {
				return mapError(err)
			}
		}
	}

	return nil
}
