package mongo

import (
	"testing"

	"girdra.dev/girdra/internal/productivity"
)

func TestOrganizationListClosingStatusIDRoundTrips(t *testing.T) {
	list := productivity.OrganizationList{
		ID:                         "dev",
		PullRequestClosingStatusID: "testing",
	}

	got := organizationListFromDTO(organizationListToDTO(list))
	if got.PullRequestClosingStatusID != list.PullRequestClosingStatusID {
		t.Fatalf("statut de clôture PR perdu dans le DTO : got %q, want %q",
			got.PullRequestClosingStatusID, list.PullRequestClosingStatusID)
	}
}
