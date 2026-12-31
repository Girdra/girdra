package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// collectionSchemas contains storage invariants only. Cross-document and
// workflow rules remain in the domain services because MongoDB cannot validate
// them atomically across collections.
var collectionSchemas = map[string]bson.M{
	"options": documentSchema(
		[]string{
			"id",
			"type",
			"label",
			"order",
			"active",
			"version",
			"created_at",
			"updated_at",
		},
		bson.M{
			"id":    stringSchema(),
			"type":  stringSchema(),
			"label": stringSchema(),
			"order": bson.M{
				"bsonType": []string{"int", "long"},
				"minimum":  int64(0),
			},
			"active":      bson.M{"bsonType": "bool"},
			"version":     positiveLongSchema(),
			"created_at":  dateSchema(),
			"updated_at":  dateSchema(),
			"archived_at": bson.M{"bsonType": []string{"date", "null"}},
		},
	),
	"settings": documentSchema([]string{"type", "updated_at"}, bson.M{
		"type":        stringSchema(),
		"document_id": stringSchema(),
		"version":     positiveLongSchema(),
		"updated_at":  dateSchema(),
		"auto_threshold": bson.M{
			"bsonType": "double",
			"minimum":  0,
			"maximum":  1,
		},
		"auto_margin": bson.M{
			"bsonType": "double",
			"minimum":  0,
			"maximum":  1,
		},
		"shortlist_limit": bson.M{
			"bsonType": []string{"int", "long"},
			"minimum":  1,
			"maximum":  10,
		},
	}),
	oidcGrantRequestsCollection: documentSchema(
		[]string{"kind", "id"},
		bson.M{
			"kind":                  stringSchema(),
			"id":                    stringSchema(),
			"client_key":            stringSchema(),
			"subject":               stringSchema(),
			"email":                 stringSchema(),
			"session_id":            stringSchema(),
			"requested_claims":      bson.M{"bsonType": "array"},
			"requested_scopes":      bson.M{"bsonType": "array"},
			"requested_actions":     bson.M{"bsonType": "array"},
			"requested_ttl_seconds": bson.M{"bsonType": []string{"long", "int"}},
			"allowed_ttl_seconds":   bson.M{"bsonType": []string{"long", "int"}},
			"credential_id":         stringSchema(),
			"credential_thumbprint": stringSchema(),
			"rp_id":                 stringSchema(),
			"redirect_uri":          stringSchema(),
			"state":                 stringSchema(),
			"policy_version":        positiveLongSchema(),
			"created_at":            dateSchema(),
			"expires_at":            dateSchema(),
			"approval_code_hash":    stringSchema(),
			"approved_at":           bson.M{"bsonType": []string{"date", "null"}},
			"approval_consumed_at":  bson.M{"bsonType": []string{"date", "null"}},
			"denied_at":             bson.M{"bsonType": []string{"date", "null"}},
		},
	),
	"oauth": oauthSchema(),
}

func oauthSchema() bson.M {
	return bson.M{"$jsonSchema": bson.M{
		"bsonType": "object",
		"required": bson.A{"kind"},
		"properties": bson.M{
			"kind":          stringSchema(),
			"id":            stringSchema(),
			"name":          stringSchema(),
			"redirect_uris": bson.M{"bsonType": "array"},
			"credential_grant_policy": bson.M{
				"bsonType": "object",
				"properties": bson.M{
					"max_ttl_seconds":    bson.M{"bsonType": []string{"long", "int"}},
					"revocation_version": nonNegativeLongSchema(),
					"allowed_rp_ids":     bson.M{"bsonType": "array"},
					"allowed_claims":     bson.M{"bsonType": "array"},
					"allowed_scopes":     bson.M{"bsonType": "array"},
					"allowed_actions":    bson.M{"bsonType": "array"},
				},
			},
			"key":          stringSchema(),
			"version":      positiveLongSchema(),
			"hash":         stringSchema(),
			"token_hash":   stringSchema(),
			"client_id":    stringSchema(),
			"family_id":    stringSchema(),
			"user_email":   stringSchema(),
			"redirect_uri": stringSchema(),
			"challenge":    stringSchema(),
			"resource":     stringSchema(),
			"subject":      stringSchema(),
			"scopes":       bson.M{"bsonType": "array"},
			"expires_at":   dateSchema(),
			"created_at":   dateSchema(),
			"issued_at":    dateSchema(),
			"last_used_at": dateSchema(),
			"revoked_at":   bson.M{"bsonType": []string{"date", "null"}},
			"archived_at":  bson.M{"bsonType": []string{"date", "null"}},
		},
		"oneOf": bson.A{
			bson.M{
				"properties": bson.M{"kind": bson.M{"enum": bson.A{oauthKindOIDCClient}}},
				"required":   bson.A{"id", "key", "name", "redirect_uris", "version", "created_at"},
			},
			bson.M{
				"properties": bson.M{
					"kind": bson.M{"enum": bson.A{oauthKindClient}},
				},
				"required": bson.A{
					"id",
					"name",
					"redirect_uris",
					"created_at",
				},
			},
			bson.M{
				"properties": bson.M{
					"kind": bson.M{"enum": bson.A{oauthKindCode}},
				},
				"required": bson.A{
					"hash",
					"client_id",
					"redirect_uri",
					"challenge",
					"expires_at",
					"created_at",
				},
			},
			bson.M{
				"properties": bson.M{
					"kind": bson.M{
						"enum": bson.A{
							oauthKindAccessToken,
							oauthKindRefreshToken,
						},
					},
				},
				"required": bson.A{
					"hash",
					"client_id",
					"family_id",
					"expires_at",
					"created_at",
				},
			},
			bson.M{
				"properties": bson.M{
					"kind": bson.M{"enum": bson.A{oauthKindAuthRefresh}},
				},
				"required": bson.A{
					"id",
					"family_id",
					"user_email",
					"token_hash",
					"issued_at",
					"last_used_at",
					"expires_at",
				},
			},
		},
	}}
}

func documentSchema(required []string, properties bson.M) bson.M {
	return bson.M{"$jsonSchema": bson.M{
		"bsonType":   "object",
		"required":   required,
		"properties": properties,
	}}
}

func stringSchema() bson.M { return bson.M{"bsonType": "string"} }

func dateSchema() bson.M { return bson.M{"bsonType": "date"} }

func positiveLongSchema() bson.M { return bson.M{"bsonType": "long", "minimum": int64(1)} }

func nonNegativeLongSchema() bson.M { return bson.M{"bsonType": "long", "minimum": int64(0)} }

func schemaCommand(collection string, validator bson.M) bson.D {
	return bson.D{
		{Key: "collMod", Value: collection},
		{Key: "validator", Value: validator},
		{Key: "validationLevel", Value: "moderate"},
		{Key: "validationAction", Value: "error"},
	}
}

func (d *Database) ensureSchemas(ctx context.Context) error {
	for collection, validator := range collectionSchemas {
		if err := d.DB.RunCommand(ctx, schemaCommand(collection, validator)).Err(); err != nil {
			return fmt.Errorf("apply schema to %s: %w", collection, err)
		}
	}

	return nil
}
