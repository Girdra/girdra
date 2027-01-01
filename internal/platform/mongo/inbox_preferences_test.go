package mongo

import (
	"testing"

	"go.girdra.dev/girdra/internal/notification"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestInboxPreferencesRequireUniqueOwnerWorkspaceIndex(t *testing.T) {
	indexes := inboxPreferencesIndexes()
	if len(indexes) != 1 || indexes[0].Options == nil {
		t.Fatalf("preferences indexes must have one unique owner/workspace index: %#v", indexes)
	}

	options := &options.IndexOptions{}
	for _, apply := range indexes[0].Options.List() {
		if err := apply(options); err != nil {
			t.Fatal(err)
		}
	}

	if options.Unique == nil || !*options.Unique {
		t.Fatalf("owner/workspace index is not unique: %#v", options.Unique)
	}

	want := bson.D{{Key: "user_id", Value: 1}, {Key: "workspace_id", Value: 1}}

	actual, err := bson.Marshal(indexes[0].Keys)
	if err != nil {
		t.Fatal(err)
	}

	expected, err := bson.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	if string(actual) != string(expected) {
		t.Fatalf("index keys = %v, want %v", indexes[0].Keys, want)
	}
}

func TestInboxPreferencesMongoDTOPreservesVersionAndScope(t *testing.T) {
	want := notification.UserPreferences{
		UserID: "owner@example.com", WorkspaceID: "workspace-a", Version: 7,
		PrimaryEvents: []string{"mention"}, Sort: "oldest", GroupBy: "context",
		ShowAll: true, OpenMode: "modal",
	}

	var got inboxPreferencesDTO

	raw, err := bson.Marshal(preferencesDTO(want))
	if err != nil {
		t.Fatal(err)
	}

	if err := bson.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	if actual := fromPreferencesDTO(got); actual.UserID != want.UserID || actual.WorkspaceID != want.WorkspaceID ||
		actual.Version != want.Version || actual.Sort != want.Sort || actual.GroupBy != want.GroupBy ||
		actual.OpenMode != want.OpenMode || actual.ShowAll != want.ShowAll ||
		len(actual.PrimaryEvents) != 1 || actual.PrimaryEvents[0] != "mention" {
		t.Fatalf("round trip = %+v, want %+v", actual, want)
	}
}
