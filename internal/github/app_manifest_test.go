package github

import "testing"

func TestCompareAppGrantSplitsAppAndInstallationGaps(t *testing.T) {
	appPermissions := map[string]string{
		"metadata": "read", "actions": "read", "checks": "read", "contents": "read",
		"issues": "write", "pull_requests": "write",
	}
	installationPermissions := map[string]string{
		"metadata": "read", "actions": "read", "checks": "read", "issues": "write", "pull_requests": "read",
	}

	gap := CompareAppGrant(
		appPermissions, []string{"pull_request", "workflow_run", "issues"},
		installationPermissions, []string{"pull_request", "workflow_run"},
	)

	if len(gap.AppPermissions) != 0 || len(gap.AppEvents) != 4 || gap.AppEvents[0] != "pull_request_review" {
		t.Fatalf("app gap = %+v", gap)
	}

	if len(gap.InstallationPermissions) != 1 || gap.InstallationPermissions[0].Name != "contents" ||
		len(gap.InstallationEvents) != 1 || gap.InstallationEvents[0] != "issues" {
		t.Fatalf("installation gap = %+v", gap)
	}

	if !CompareAppGrant(ManifestPermissions, ManifestEvents, ManifestPermissions, ManifestEvents).Empty() {
		t.Fatal("the manifest profile must be up to date")
	}

	if gap := CompareAppGrant(
		map[string]string{"issues": "read"},
		ManifestEvents,
		nil,
		ManifestEvents,
	); len(
		gap.AppPermissions,
	) != 6 {
		t.Fatalf("read below write must be missing: %+v", gap.AppPermissions)
	}
}
