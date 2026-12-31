package mongo

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	driverMongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	organizationItemPublicIDIndexName = "organization_items_public_id_by_owner_v33"
	savedViewIdentityIndexName        = "saved_views_owner_id_unique_v32"
)

func organizationItemReadIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}}},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "list_id", Value: 1},
				{Key: "status", Value: 1},
				{Key: "status_changed_at", Value: 1},
				{Key: "id", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "list_id", Value: 1},
				{Key: "order", Value: 1},
				{Key: "id", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "list_id", Value: 1},
				{Key: "parent_id", Value: 1},
				{Key: "order", Value: 1},
				{Key: "id", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "list_id", Value: 1},
				{Key: "idempotency_key", Value: 1},
			},
			Options: options.Index().SetUnique(true).SetPartialFilterExpression(
				bson.M{"idempotency_key": bson.M{"$exists": true}},
			),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "archived_at", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "$**", Value: "text"},
			},
			Options: options.Index().SetDefaultLanguage("french").SetName("item_content_text"),
		},
		organizationItemPublicIDIndex(),
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "list_id", Value: 1},
				{Key: "archived_at", Value: 1},
			},
		},
	}
}

func organizationListReadIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}}},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "created_at", Value: 1}}},
		{
			Keys: bson.D{
				{Key: "visibility", Value: 1},
				{Key: "shared_with", Value: 1},
				{Key: "created_at", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "space_id", Value: 1},
				{Key: "folder_id", Value: 1},
				{Key: "order", Value: 1},
				{Key: "id", Value: 1},
			},
		},
		{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "archived_at", Value: 1}}},
		{Keys: bson.D{{Key: "shared_with", Value: 1}, {Key: "archived_at", Value: 1}}},
	}
}

func itemCommentReadIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "item_id", Value: 1},
				{Key: "archived_at", Value: 1},
				{Key: "created_at", Value: 1},
				{Key: "id", Value: 1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "body", Value: "text"},
			},
			Options: options.Index().SetDefaultLanguage("french").SetName("owner_item_comment_body_text"),
		},
	}
}

func itemAttachmentSearchIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{{
		Keys: bson.D{
			{Key: "owner_id", Value: 1},
			{Key: "original_filename", Value: "text"},
		},
		Options: options.Index().SetDefaultLanguage("french").SetName("owner_item_attachment_name_text"),
	}}
}

// organizationItemPublicIDIndex guarantees that a public identifier names one
// item only, whichever writer allocated it.
func organizationItemPublicIDIndex() driverMongo.IndexModel {
	return driverMongo.IndexModel{
		Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "public_id", Value: 1}},
		Options: options.Index().
			SetName(organizationItemPublicIDIndexName).
			SetUnique(true).
			SetPartialFilterExpression(bson.M{"public_id": bson.M{"$type": "string"}}),
	}
}

func savedViewIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{{
		Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
		Options: options.Index().SetName(savedViewIdentityIndexName).SetUnique(true),
	}}
}

func workflowExecutionScopeIndex() driverMongo.IndexModel {
	return driverMongo.IndexModel{
		Keys: bson.D{
			{Key: "owner_id", Value: 1},
			{Key: "workspace_id", Value: 1},
			{Key: "workflow_id", Value: 1},
			{Key: "occurrence_key", Value: 1},
		},
		Options: options.Index().SetUnique(true),
	}
}
