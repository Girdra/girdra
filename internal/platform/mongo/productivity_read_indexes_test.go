package mongo

// French search text is intentional: the excerpt and highlight must preserve accented content.

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	driverMongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"go.girdra.dev/girdra/internal/productivity"
)

func indexKeyPaths(models []driverMongo.IndexModel) [][]string {
	keys := make([][]string, len(models))
	for index, model := range models {
		definition, ok := model.Keys.(bson.D)
		if !ok {
			continue
		}

		for _, key := range definition {
			keys[index] = append(keys[index], key.Key)
		}
	}

	return keys
}

func TestOrganizationItemReadIndexesCoverItemLookupsAndListOrdering(t *testing.T) {
	got := indexKeyPaths(organizationItemReadIndexes())

	want := [][]string{
		{"owner_id", "id"},
		{"owner_id", "list_id", "status", "status_changed_at", "id"},
		{"owner_id", "list_id", "order", "id"},
		{"owner_id", "list_id", "parent_id", "order", "id"},
		{"owner_id", "list_id", "idempotency_key"},
		{"owner_id", "archived_at"},
		{"$**"},
		{"owner_id", "public_id"},
		{"owner_id", "list_id", "archived_at"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("organization item index keys = %v, want %v", got, want)
	}

	textIndex := options.IndexOptions{}
	for _, set := range organizationItemReadIndexes()[6].Options.List() {
		if err := set(&textIndex); err != nil {
			t.Fatalf("apply text index option: %v", err)
		}
	}

	if textIndex.DefaultLanguage == nil || *textIndex.DefaultLanguage != searchLanguage {
		t.Fatalf("item text index must not favour one language: %+v", textIndex)
	}

	idempotency := options.IndexOptions{}
	for _, set := range organizationItemReadIndexes()[4].Options.List() {
		if err := set(&idempotency); err != nil {
			t.Fatalf("apply idempotency index option: %v", err)
		}
	}

	if idempotency.Unique == nil || !*idempotency.Unique ||
		idempotency.PartialFilterExpression == nil {
		t.Fatalf("idempotency index must be unique and partial: %+v", idempotency)
	}
}

func TestOrganizationListReadIndexesCoverOwnerAndSharedListQueries(t *testing.T) {
	got := indexKeyPaths(organizationListReadIndexes())

	want := [][]string{
		{"owner_id", "id"},
		{"owner_id", "created_at"},
		{"visibility", "shared_with", "created_at"},
		{"owner_id", "space_id", "folder_id", "order", "id"},
		{"owner_id", "archived_at"},
		{"shared_with", "archived_at"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("organization list index keys = %v, want %v", got, want)
	}
}

func TestItemCommentReadIndexesBoundOwnerItemArchiveAndOrderLookup(t *testing.T) {
	got := indexKeyPaths(itemCommentReadIndexes())

	want := [][]string{
		{"owner_id", "id"},
		{"owner_id", "item_id", "archived_at", "created_at", "id"},
		{"owner_id", "body"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("item comment index keys = %v, want %v", got, want)
	}
}

func TestItemAttachmentSearchIndexIsOwnerScopedAndLanguageNeutral(t *testing.T) {
	model := itemAttachmentSearchIndexes()[0]
	got := indexKeyPaths([]driverMongo.IndexModel{model})

	want := [][]string{{"owner_id", "original_filename"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("attachment search index keys = %v, want %v", got, want)
	}

	indexOptions := options.IndexOptions{}
	for _, set := range model.Options.List() {
		if err := set(&indexOptions); err != nil {
			t.Fatalf("apply attachment index option: %v", err)
		}
	}

	if indexOptions.DefaultLanguage == nil || *indexOptions.DefaultLanguage != searchLanguage {
		t.Fatalf("attachment text index must not favour one language: %+v", indexOptions)
	}
}

func TestSearchExcerptMatchesDescriptionAndCustomFieldWithFrenchAccents(t *testing.T) {
	item := productivity.Item{
		Title:       "Ranger le placard",
		Description: "Préparer le café avant la réunion",
		Fields: map[string]productivity.CustomValue{
			"note": {Type: productivity.FieldText, Text: "Acheter du pain à la boulangerie"},
		},
	}

	excerpt, highlight, distance, matched := matchItemSearchText(item, "cafe")
	if !matched || distance != 0 || excerpt != item.Description || highlight != "café" {
		t.Fatalf("description match = %q/%q/%d/%t", excerpt, highlight, distance, matched)
	}

	excerpt, highlight, distance, matched = matchItemSearchText(item, "boulangerie")
	if !matched || distance != 0 || excerpt != item.Fields["note"].Text || highlight != "boulangerie" {
		t.Fatalf("custom field match = %q/%q/%d/%t", excerpt, highlight, distance, matched)
	}
}

func TestMongoSearchQueryGeneratesBoundedOneEditCandidates(t *testing.T) {
	variants := strings.Fields(mongoSearchQuery("comtpe"))
	foundCompte := false

	for _, variant := range variants {
		if variant == "compte" {
			foundCompte = true

			break
		}
	}

	if !foundCompte {
		t.Fatalf("transposed spelling candidate missing from %v", variants)
	}

	if len(variants) > 2048 {
		t.Fatalf("typo candidates = %d, maximum is 2048", len(variants))
	}

	foundMissingConsonant := false

	for _, variant := range strings.Fields(mongoSearchQuery("comte")) {
		if variant == "compte" {
			foundMissingConsonant = true

			break
		}
	}

	if !foundMissingConsonant {
		t.Fatal("missing-consonant candidate was not generated")
	}

	highlight, distance, matched := matchSearchText("Compte rendu préparé", "comtpe")
	if !matched || distance != 1 || highlight != "Compte" {
		t.Fatalf("fuzzy comment match = %q/%d/%t", highlight, distance, matched)
	}
}

func TestMongoFuzzySearchQueryExcludesExactTermsAndSkipsLongQueries(t *testing.T) {
	variants := strings.Fields(mongoFuzzySearchQuery("round"))
	foundApproximate := false

	for _, variant := range variants {
		if variant == "round" {
			t.Fatal("fuzzy query should not include the exact token")
		}

		if variant == "pound" {
			foundApproximate = true
		}
	}

	if !foundApproximate {
		t.Fatalf("fuzzy query does not include an edit-distance-one token: %v", variants)
	}

	if query := mongoFuzzySearchQuery("one two three four"); query != "" {
		t.Fatalf("long query unexpectedly expanded to fuzzy terms: %q", query)
	}
}

func TestMatchSearchTextRequiresEveryQueryToken(t *testing.T) {
	if _, _, matched := matchSearchText("Compte rendu préparé", "compte rendu"); !matched {
		t.Fatal("all exact query tokens should match")
	}

	if _, _, matched := matchSearchText("Compte uniquement", "compte rendu"); matched {
		t.Fatal("a partial multi-term candidate must not match")
	}

	if _, _, matched := matchSearchText("Rendu seulement", "compte rendu"); matched {
		t.Fatal("a later-token-only candidate must not match")
	}
}

func TestItemCommentCursorRoundTripsStableSortPosition(t *testing.T) {
	createdAt := time.Date(2026, 11, 21, 12, 0, 0, 123, time.UTC)
	cursor := encodeItemCommentCursor(productivity.ItemComment{ID: "comment-42", CreatedAt: createdAt})

	decoded, err := decodeItemCommentCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}

	if decoded.ID != "comment-42" || !decoded.CreatedAt.Equal(createdAt) {
		t.Fatalf("decoded cursor = %+v", decoded)
	}

	if _, err = decodeItemCommentCursor("invalid"); err == nil {
		t.Fatal("invalid cursor was accepted")
	}
}
