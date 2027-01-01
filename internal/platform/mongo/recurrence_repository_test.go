package mongo

import (
	"reflect"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/recurrence"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestRecurrenceRuleIdempotencyIndexIsUniqueAndPartial(t *testing.T) {
	indexes := recurrenceRuleIndexes()
	if len(indexes) != 3 {
		t.Fatalf("recurrence rule index count = %d, want 3", len(indexes))
	}

	keys, ok := indexes[2].Keys.(bson.D)
	if !ok {
		t.Fatalf("recurrence idempotency index keys have type %T, want bson.D", indexes[2].Keys)
	}

	got := make([]string, 0, len(keys))
	for _, key := range keys {
		got = append(got, key.Key)
	}

	want := []string{"ownerid", "target", "targetid", "idempotencykey"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recurrence idempotency index keys = %v, want %v", got, want)
	}

	configured := options.IndexOptions{}
	for _, set := range indexes[2].Options.List() {
		if err := set(&configured); err != nil {
			t.Fatalf("apply recurrence idempotency index option: %v", err)
		}
	}

	if configured.Unique == nil || !*configured.Unique || configured.PartialFilterExpression == nil {
		t.Fatalf("recurrence idempotency index must be unique and partial: %+v", configured)
	}
}

func TestRecurrenceRuleDTOReadsHistoricalLowercaseDocumentAndPreservesAbsentKey(t *testing.T) {
	now := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	historical := bson.M{
		"id": "rule-1", "ownerid": "owner-1", "workspaceid": "workspace-1",
		"target": "task", "targetid": "item-1", "itemid": "item-1", "listid": "list-1",
		"title": "Daily", "body": "", "route": "", "timezone": "UTC", "strategy": "reuse_task",
		"nextstatus": "", "frequency": "daily", "interval": int32(1), "weekdays": bson.A{},
		"dayofmonth": int32(0), "position": nil, "month": int32(0), "calendardates": bson.A{},
		"startat": now, "endat": nil, "maxcount": int32(0), "paused": false, "version": int64(4),
		"archivedat": nil, "createdat": now, "updatedat": now,
	}

	raw, err := bson.Marshal(historical)
	if err != nil {
		t.Fatal(err)
	}

	var document recurrenceRuleDTO
	if err = bson.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}

	rule := document.rule()
	if rule.OwnerID != "owner-1" || rule.Version != 4 || rule.IdempotencyKey != "" ||
		rule.ArchivedAt != nil || !rule.StartAt.Equal(now) {
		t.Fatalf("historical lowercase document decoded incorrectly: %+v", rule)
	}

	encoded, err := bson.Marshal(recurrenceRuleDocument(rule))
	if err != nil {
		t.Fatal(err)
	}

	var roundTrip bson.M
	if err = bson.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}

	if _, exists := roundTrip["idempotencykey"]; exists {
		t.Fatalf("empty optional idempotencykey must stay absent: %#v", roundTrip)
	}

	if roundTrip["ownerid"] != "owner-1" || roundTrip["version"] != int64(4) {
		t.Fatalf("round-trip changed historical keys or values: %#v", roundTrip)
	}

	var decodedRoundTrip recurrenceRuleDTO
	if err = bson.Unmarshal(encoded, &decodedRoundTrip); err != nil {
		t.Fatal(err)
	}

	if !decodedRoundTrip.StartAt.Equal(now) {
		t.Fatalf("round-trip changed UTC time: %s", decodedRoundTrip.StartAt)
	}

	rule.IdempotencyKey = "request-1"

	roundTrip, err = marshalRecurrenceRuleDocument(rule)
	if err != nil {
		t.Fatal(err)
	}

	if roundTrip["idempotencykey"] != "request-1" {
		t.Fatalf("idempotency key was not persisted under its historical key: %#v", roundTrip)
	}

	archivedAt := now.Add(time.Hour)
	rule.ArchivedAt = &archivedAt
	rule.Version = 5

	encodedArchived, err := bson.Marshal(recurrenceRuleDocument(rule))
	if err != nil {
		t.Fatal(err)
	}

	var archivedDocument recurrenceRuleDTO
	if err = bson.Unmarshal(encodedArchived, &archivedDocument); err != nil {
		t.Fatal(err)
	}

	restoredArchived := archivedDocument.rule()
	if restoredArchived.Version != 5 || restoredArchived.ArchivedAt == nil ||
		!restoredArchived.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("recurrence archive/version did not round-trip: %+v", restoredArchived)
	}
}

func marshalRecurrenceRuleDocument(rule recurrence.Rule) (bson.M, error) {
	raw, err := bson.Marshal(recurrenceRuleDocument(rule))
	if err != nil {
		return nil, err
	}

	var result bson.M

	err = bson.Unmarshal(raw, &result)

	return result, err
}
