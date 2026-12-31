package mongo

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestProjectInvalidationScopesOrganizationItem(t *testing.T) {
	event := liveChangeEvent{
		FullDocument: bson.M{
			"id": "item-1", "owner_id": "owner-1", "workspace_id": "space-1", "list_id": "list-1",
		},
	}

	got, ok := ProjectInvalidation("organization_items", event)
	if !ok {
		t.Fatal("expected organization item invalidation")
	}

	if got.OwnerID != "owner-1" || got.WorkspaceID != "space-1" || got.ListID != "list-1" ||
		got.ItemID != "item-1" || got.Scope != "item" {
		t.Fatalf("unexpected projection: %#v", got)
	}
}

func TestProjectInvalidationFallbackAndFiltering(t *testing.T) {
	event := liveChangeEvent{
		DocumentKey: struct {
			ID bson.RawValue `bson:"_id"`
		}{ID: stringKey(t, "fallback-id")},
		FullDocument: bson.M{"owner_id": "owner-1", "list_id": "list-1"},
	}

	got, ok := ProjectInvalidation("organization_items", event)
	if !ok || got.ItemID != "fallback-id" || got.ListID != "list-1" {
		t.Fatalf("projection = %#v, accepted=%v", got, ok)
	}

	if _, ok := ProjectInvalidation("organization_items", liveChangeEvent{FullDocument: bson.M{}}); ok {
		t.Fatal("ownerless change must not be broadcast")
	}

	if _, ok := ProjectInvalidation("unrelated", event); ok {
		t.Fatal("unrelated collection must be filtered")
	}
}

func TestProjectInvalidationNotificationIsOwnerScoped(t *testing.T) {
	got, ok := ProjectInvalidation("notifications", liveChangeEvent{FullDocument: bson.M{
		"user_id": "user-1", "workspace_id": "space-1",
	}})
	if !ok || got.OwnerID != "user-1" || got.WorkspaceID != "space-1" ||
		got.Scope != "owner" || got.Resource != "inbox" {
		t.Fatalf("unexpected projection: %#v, accepted=%v", got, ok)
	}
}

func TestProjectInvalidationRecurrenceUsesItsOwnerAndTarget(t *testing.T) {
	got, ok := ProjectInvalidation("recurrence_rules", liveChangeEvent{FullDocument: bson.M{
		"ownerid": "owner-1", "workspaceid": "space-1", "listid": "list-1",
		"itemid": "item-1", "version": int64(3),
	}})
	if !ok || got.OwnerID != "owner-1" || got.WorkspaceID != "space-1" ||
		got.ListID != "list-1" || got.ItemID != "item-1" || got.Resource != "item" ||
		got.Scope != "item" || got.Version != 3 {
		t.Fatalf("unexpected recurrence projection: %#v, accepted=%v", got, ok)
	}
}

func TestProjectInvalidationCoversRuntimeConfigurationFamilies(t *testing.T) {
	for _, fixture := range []struct {
		collection string
		resource   string
	}{
		{"organization_options", "option"},
		{"inbox_preferences", "inbox"},
	} {
		got, ok := ProjectInvalidation(fixture.collection, liveChangeEvent{
			FullDocument: bson.M{"owner_id": "owner-1", "workspace_id": "space-1", "version": int64(2)},
		})
		if !ok || got.OwnerID != "owner-1" || got.Resource != fixture.resource {
			t.Fatalf("%s projection = %#v, accepted=%v", fixture.collection, got, ok)
		}
	}
}

func stringKey(t *testing.T, value string) bson.RawValue {
	t.Helper()

	valueType, data, err := bson.MarshalValue(value)
	if err != nil {
		t.Fatal(err)
	}

	return bson.RawValue{Type: valueType, Value: data}
}

func TestProjectInvalidationGroupsGitHubReadModels(t *testing.T) {
	for _, collection := range []string{
		"github_pull_requests", githubActionRunsCollection, githubActionJobsCollection,
		githubActionWorkflowsCollection, githubCheckRunsCollection,
	} {
		got, ok := ProjectInvalidation(collection, liveChangeEvent{FullDocument: bson.M{
			"owner_id": "owner", "list_id": "ignored",
		}})
		if !ok || got.Resource != "github" || got.OwnerID != "owner" || got.ListID != "" {
			t.Fatalf("%s: invalidation = %+v ok = %v", collection, got, ok)
		}
	}
}
