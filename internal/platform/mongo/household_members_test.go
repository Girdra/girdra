package mongo

import (
	"reflect"
	"testing"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/household"
)

func TestHouseholdMemberApplicationGrantsRoundTrip(t *testing.T) {
	value := household.Member{
		ID: "member-1", OwnerID: "owner@example.com", Email: "member@example.com",
		Role: actor.RoleMember, Apps: []string{"chores", "family-dashboard"},
	}

	got := householdMemberFromDTO(householdMemberToDTO(value))
	if !reflect.DeepEqual(got.Apps, value.Apps) {
		t.Fatalf("apps = %#v, want %#v", got.Apps, value.Apps)
	}

	legacy := householdMemberFromDTO(householdMemberDTO{ID: "legacy-member"})
	if len(legacy.Apps) != 0 {
		t.Fatalf("legacy member app grants = %#v, want empty", legacy.Apps)
	}
}
