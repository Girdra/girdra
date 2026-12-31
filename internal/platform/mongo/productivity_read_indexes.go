package mongo

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	driverMongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	organizationItemPublicIDIndexName = "organization_items_public_id_by_owner_v33"
	savedViewIdentityIndexName        = "saved_views_owner_id_unique_v32"

	itemContentTextIndexName = "item_content_text"
	itemCommentTextIndexName = "owner_item_comment_body_text"
	attachmentTextIndexName  = "owner_item_attachment_name_text"

	// searchLanguage keeps every word as written: a language would drop its own
	// stop words from the content of all the others. Accents and case are ignored
	// in any case, and plurals or typos are found by the one-edit variants of the
	// query. MongoDB refuses to change it on an existing index: see
	// dropSearchIndexesOfAnotherLanguage.
	searchLanguage = "none"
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
			Options: options.Index().SetDefaultLanguage(searchLanguage).SetName(itemContentTextIndexName),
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
			Options: options.Index().SetDefaultLanguage(searchLanguage).SetName(itemCommentTextIndexName),
		},
	}
}

func itemAttachmentSearchIndexes() []driverMongo.IndexModel {
	return []driverMongo.IndexModel{{
		Keys: bson.D{
			{Key: "owner_id", Value: 1},
			{Key: "original_filename", Value: "text"},
		},
		Options: options.Index().SetDefaultLanguage(searchLanguage).SetName(attachmentTextIndexName),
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
