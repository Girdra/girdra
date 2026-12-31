package mongo

import "testing"

func TestGitHubIssueLinkCASFilterRequiresExpectedVersion(t *testing.T) {
	filter := githubIssueLinkCASFilter("owner", "link-id", 7)
	if filter["owner_id"] != "owner" || filter["id"] != "link-id" || filter["version"] != uint64(7) ||
		len(filter) != 3 {
		t.Fatalf("CAS filter = %#v", filter)
	}
}
