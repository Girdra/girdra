package mongo

import (
	"testing"

	"go.girdra.dev/girdra/internal/productivity"
)

func TestOrganizationListClosingStatusIDRoundTrips(t *testing.T) {
	list := productivity.OrganizationList{
		ID:                         "dev",
		PullRequestClosingStatusID: "testing",
	}

	got := organizationListFromDTO(organizationListToDTO(list))
	if got.PullRequestClosingStatusID != list.PullRequestClosingStatusID {
		t.Fatalf("pull request closing status lost in DTO: got %q, want %q",
			got.PullRequestClosingStatusID, list.PullRequestClosingStatusID)
	}
}
