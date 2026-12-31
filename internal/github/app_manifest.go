package github

import (
	"slices"
	"strings"
)

// ManifestPermissions and ManifestEvents are the GitHub App profile Girdra
// needs. The creation manifest declares them; for an App created earlier,
// AppGrantGap tells what is still missing, since GitHub offers no API to
// change the permissions or events of an existing App.
var ManifestPermissions = map[string]string{
	"metadata":      permissionRead,
	"actions":       permissionRead,
	"checks":        permissionRead,
	"contents":      permissionRead,
	"issues":        permissionWrite,
	"pull_requests": permissionRead,
}

const (
	permissionRead  = "read"
	permissionWrite = "write"
)

// ManifestEvents each rely on one permission above: issues (issues),
// pull_request and pull_request_review (pull_requests), push (contents),
// workflow_run and workflow_job (actions), check_run (checks).
var ManifestEvents = []string{
	"issues",
	"pull_request",
	"pull_request_review",
	"push",
	"workflow_run",
	"workflow_job",
	"check_run",
}

// PermissionGap is a permission granted below what Girdra needs.
type PermissionGap struct {
	Name     string
	Required string
	Current  string
}

// AppGrantGap lists, for an App registration and one of its installations,
// what the App owner must still add and what the installation must still
// accept.
type AppGrantGap struct {
	AppPermissions          []PermissionGap
	AppEvents               []string
	InstallationPermissions []PermissionGap
	InstallationEvents      []string
}

func (g AppGrantGap) Empty() bool {
	return len(g.AppPermissions) == 0 && len(g.AppEvents) == 0 &&
		len(g.InstallationPermissions) == 0 && len(g.InstallationEvents) == 0
}

func permissionLevel(value string) int {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "admin":
		return 3
	case permissionWrite:
		return 2
	case permissionRead:
		return 1
	default:
		return 0
	}
}

func missingPermissions(granted map[string]string) []PermissionGap {
	result := make([]PermissionGap, 0)

	for name, required := range ManifestPermissions {
		if permissionLevel(granted[name]) < permissionLevel(required) {
			result = append(result, PermissionGap{Name: name, Required: required, Current: granted[name]})
		}
	}

	slices.SortFunc(result, func(left, right PermissionGap) int { return strings.Compare(left.Name, right.Name) })

	return result
}

func missingEvents(granted []string) []string {
	result := make([]string, 0)

	for _, event := range ManifestEvents {
		if !slices.ContainsFunc(granted, func(value string) bool { return strings.EqualFold(value, event) }) {
			result = append(result, event)
		}
	}

	return result
}

// CompareAppGrant compares what GitHub grants to the Girdra profile. A
// permission or event missing on the App is listed there only; one the App
// has but the installation lacks waits for the installation's acceptance.
func CompareAppGrant(appPermissions map[string]string, appEvents []string,
	installationPermissions map[string]string, installationEvents []string,
) AppGrantGap {
	gap := AppGrantGap{AppPermissions: missingPermissions(appPermissions), AppEvents: missingEvents(appEvents)}

	for _, value := range missingPermissions(installationPermissions) {
		if !slices.ContainsFunc(gap.AppPermissions, func(app PermissionGap) bool { return app.Name == value.Name }) {
			gap.InstallationPermissions = append(gap.InstallationPermissions, value)
		}
	}

	for _, event := range missingEvents(installationEvents) {
		if !slices.Contains(gap.AppEvents, event) {
			gap.InstallationEvents = append(gap.InstallationEvents, event)
		}
	}

	return gap
}
