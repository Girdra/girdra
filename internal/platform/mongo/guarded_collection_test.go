package mongo

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestGuardFilterKeepsWhatTheRepositoriesSearchFor(t *testing.T) {
	// The limit counts bytes: a two-byte character (U+00E9) fills it with half as many characters.
	longest := strings.Repeat("\u00e9", maxFilterText/2)

	filters := []any{
		bson.M{"owner_id": "owner@example.test", "id": "01a2d12a-3b3f-7afa-80c7-ede9e4d71fa8"},
		bson.M{"_id": "user:" + strings.Repeat("a", 254)},
		bson.M{"redirect_uri": "https://example.test/callback?state=" + strings.Repeat("x", 2048)},
		bson.M{"text": longest},
		bson.M{"$and": []bson.M{{"kind": "code"}, {"expires_at": bson.M{"$gt": time.Now()}}}},
		bson.D{{Key: "status", Value: bson.D{{Key: "$in", Value: bson.A{"todo", "doing"}}}}},
		bson.M{"revoked_at": nil, "count": 3, "active": true, "bytes": []byte{0, 1, 2}},
		bson.A{bson.M{"$match": bson.M{"owner_id": "a"}}, bson.M{"$sort": bson.D{{Key: "created_at", Value: -1}}}},
		bson.M{"_id": bson.NewObjectID()},
		nil,
	}

	for _, filter := range filters {
		if _, err := guardFilter(filter); err != nil {
			t.Errorf("guardFilter(%v) = %v, want the filter kept", filter, err)
		}
	}
}

func TestGuardFilterRefusesWhatCannotBeAnIdentifier(t *testing.T) {
	refused := map[string]any{
		"an object decoded from a request": bson.M{"owner_id": map[string]any{"$ne": ""}},
		"a nested decoded object":          bson.M{"$or": []any{map[string]any{"id": map[string]any{"$gt": ""}}}},
		"a text that is not UTF-8":         bson.M{"id": "a\xffb"},
		"a NUL character":                  bson.M{"id": "a\x00b"},
		"a text over the limit":            bson.M{"id": strings.Repeat("a", maxFilterText+1)},
		"a key with a NUL character":       bson.M{"a\x00b": "x"},
		"a pair with a bad key":            bson.D{{Key: "a\x00b", Value: "x"}},
	}

	for name, filter := range refused {
		if _, err := guardFilter(filter); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: error = %v, want invalid", name, err)
		}
	}
}

func TestGuardFilterStopsRunawayNesting(t *testing.T) {
	filter := bson.M{"id": "x"}
	for range maxOperandDepth + 2 {
		filter = bson.M{"$and": []bson.M{filter}}
	}

	if _, err := guardFilter(filter); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("error = %v, want invalid", err)
	}
}

func TestGuardUpdateKeepsStoredContentWhateverItsLength(t *testing.T) {
	description := strings.Repeat("Line with an accent \u00e9\n", 20_000) + "a\x00b"

	update := bson.M{"$set": bson.M{"description": description, "title": "\u00c9t\u00e9", "tags": []string{"a", "b"}}}
	if _, err := guardUpdate(update); err != nil {
		t.Fatalf("guardUpdate = %v, want the content kept", err)
	}

	if _, err := guardUpdate(bson.M{"$set": map[string]any{"description": "x"}}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a decoded object was accepted: %v", err)
	}
}

func TestRefusedQueriesAreNotSent(t *testing.T) {
	// A collection without a connection: anything that reached the driver would panic or fail differently.
	collection := &safeCollection{}
	bad := bson.M{"id": map[string]any{"$ne": ""}}

	if result := collection.FindOne(t.Context(), bad); !errors.Is(result.Err(), domain.ErrInvalid) {
		t.Fatalf("FindOne error = %v, want invalid", result.Err())
	}

	if _, err := collection.DeleteMany(t.Context(), bad); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("DeleteMany error = %v, want invalid", err)
	}

	if _, err := collection.UpdateOne(
		t.Context(),
		bad,
		bson.M{"$set": bson.M{"a": 1}},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("UpdateOne error = %v, want invalid", err)
	}
}
