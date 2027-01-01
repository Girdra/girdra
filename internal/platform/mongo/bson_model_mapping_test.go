package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/workflow"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWorkflowDocumentPreservesNestedHistoricalBSONKeys(t *testing.T) {
	archivedAt := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	value := workflow.Workflow{
		ID: "workflow-1", OwnerID: "owner-1", WorkspaceID: "workspace-1", Name: "Demo",
		Version: 3, Active: true, ArchivedAt: &archivedAt,
		Triggers: []workflow.Trigger{{
			Kind: workflow.StatusAge, Source: "item", Event: "status_age",
			LocationID: "list-1", Conditions: []workflow.Condition{{Field: "status", Equals: "Actif"}},
		}},
		Variables: []workflow.Variable{{Name: "title", Type: workflow.String}},
		Actions: []workflow.Action{{
			Tool: "item.update", Parameters: map[string]workflow.Value{
				"title": {Type: workflow.String, Reference: "$item.title"},
			},
		}},
		Retry: workflow.RetryPolicy{MaxAttempts: 2, InitialDelay: time.Second, MaxDelay: time.Minute},
	}

	raw, err := bson.Marshal(workflowToDocument(value))
	if err != nil {
		t.Fatal(err)
	}

	document := bson.Raw(raw)

	trigger := document.Lookup("triggers").Array().Index(0).Document()
	if location, ok := trigger.Lookup("location_id").StringValueOK(); !ok || location != "list-1" {
		t.Fatalf("trigger location key changed: %s", trigger)
	}

	condition := trigger.Lookup("conditions").Array().Index(0).Document()
	field, _ := condition.Lookup("field").StringValueOK()

	equals, _ := condition.Lookup("equals").StringValueOK()
	if field != "status" || equals != "Actif" {
		t.Fatalf("condition BSON shape changed: %s", condition)
	}

	retry := document.Lookup("retry").Document()
	attempts, _ := retry.Lookup("max_attempts").Int32OK()

	delay, _ := retry.Lookup("initial_delay").Int64OK()
	if attempts != 2 || delay != int64(time.Second) {
		t.Fatalf("retry BSON shape changed: %s", retry)
	}

	var decoded workflowDocument
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	got := decoded.domain()
	if got.Version != value.Version || got.Triggers[0].LocationID != value.Triggers[0].LocationID ||
		got.Actions[0].Parameters["title"].Reference != "$item.title" ||
		got.Retry.InitialDelay != time.Second || got.ArchivedAt == nil ||
		!got.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("workflow round-trip changed domain values: %+v", got)
	}
}

func TestOIDCCredentialPolicyDTOKeepsOptionalZeroFieldsAbsent(t *testing.T) {
	policy := oidcCredentialGrantPolicyDocument(oidcclient.CredentialGrantPolicy{})

	raw, err := bson.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}

	var got bson.M
	if err = bson.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	if len(got) != 0 {
		t.Fatalf("zero credential policy fields must remain absent: %#v", got)
	}

	historical := bson.M{
		"max_ttl_seconds": int64(900), "revocation_version": int64(7),
		"allowed_rp_ids": bson.A{"girdra"}, "allowed_claims": bson.A{"roles"},
	}

	raw, err = bson.Marshal(historical)
	if err != nil {
		t.Fatal(err)
	}

	var decoded oidcCredentialGrantPolicyDTO
	if err = bson.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	roundTrip := oidcCredentialGrantPolicyDocument(decoded.policy())

	raw, err = bson.Marshal(roundTrip)
	if err != nil {
		t.Fatal(err)
	}

	got = bson.M{}
	if err = bson.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	if got["max_ttl_seconds"] != int64(900) || got["revocation_version"] != int64(7) ||
		len(got) != 4 {
		t.Fatalf("credential policy historical fields changed: %#v", got)
	}
}

func TestJournalEventDTOPreservesOwnerKeysAndUTC(t *testing.T) {
	now := time.Date(2026, 12, 12, 21, 0, 0, 0, time.FixedZone("offset", 2*60*60))
	event := live.JournalEvent{
		ID: "event-1", OwnerID: "owner-1", WorkspaceID: "workspace-1",
		Seq: 4, Entity: "item", EntityID: "item-1", Version: 2,
		Operation: "updated", ClientMutationID: "client-1", OccurredAt: now,
	}

	raw, err := bson.Marshal(journalEventDocument(event))
	if err != nil {
		t.Fatal(err)
	}

	var got bson.M
	if err = bson.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"owner_id", "workspace_id", "entity_id", "client_mutation_id", "occurred_at"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("journal field %q absent from BSON: %#v", key, got)
		}
	}

	decoded := journalEventDTO{
		ID: "event-1", OwnerID: "owner-1", WorkspaceID: "workspace-1",
		Seq: 4, Entity: "item", EntityID: "item-1", Version: 2,
		Operation: "updated", ClientMutationID: "client-1", OccurredAt: now.UTC(),
	}.event()
	if !decoded.OccurredAt.Equal(now) || decoded.OccurredAt.Location() != time.UTC {
		t.Fatalf("journal timestamp is not UTC after conversion: %s", decoded.OccurredAt)
	}
}
