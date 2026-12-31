package mongo

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCollectionSchemasProtectStorageInvariants(t *testing.T) {
	for _, collection := range []string{"options", "settings"} {
		t.Run(collection, func(t *testing.T) {
			validator, ok := collectionSchemas[collection]
			if !ok {
				t.Fatalf("schema missing")
			}

			jsonSchema, ok := validator["$jsonSchema"].(bson.M)
			if !ok {
				t.Fatalf(
					"validator = %#v, want $jsonSchema document",
					validator,
				)
			}

			if jsonSchema["bsonType"] != "object" {
				t.Fatalf("bsonType = %#v, want object", jsonSchema["bsonType"])
			}

			required, ok := jsonSchema["required"].([]string)
			if !ok || len(required) == 0 {
				t.Fatalf(
					"required = %#v, want a non-empty field list",
					jsonSchema["required"],
				)
			}
		})
	}
}

func TestSchemaCommandUsesModerateValidationForLegacyDocuments(t *testing.T) {
	command := schemaCommand("options", collectionSchemas["options"])

	if value := schemaCommandValue(command, "collMod"); value != "options" {
		t.Fatalf("collMod = %#v", value)
	}

	if value := schemaCommandValue(command, "validationLevel"); value != "moderate" {
		t.Fatalf("validationLevel = %#v", value)
	}

	if value := schemaCommandValue(command, "validationAction"); value != "error" {
		t.Fatalf("validationAction = %#v", value)
	}
}

func schemaCommandValue(command bson.D, key string) any {
	for _, element := range command {
		if element.Key == key {
			return element.Value
		}
	}

	return nil
}
