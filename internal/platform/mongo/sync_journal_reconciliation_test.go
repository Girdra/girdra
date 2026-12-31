package mongo

import (
	"testing"
	"time"
)

func TestWorkspaceReconciliationDetectsUnjournaledStateWithoutDuplicatingCoveredItems(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	oldUpdate := now.Add(-2 * time.Hour)

	items := []syncItemStateDTO{
		{
			ID: "missed-update", Version: 2,
			CreatedAt: &oldUpdate, UpdatedAt: &now,
		},
		{
			ID: "already-journaled", Version: 3,
			CreatedAt: &oldUpdate, UpdatedAt: &now,
		},
		{
			ID: "legacy-baseline", Version: 1,
			CreatedAt: &oldUpdate, UpdatedAt: &oldUpdate,
		},
		{
			ID: "recent-legacy-create", Version: 1,
			CreatedAt: &now, UpdatedAt: &now,
		},
	}
	heads := []syncItemHeadDTO{
		{
			EntityID: "missed-update", Version: 1,
			UpdatedAt: &oldUpdate,
		},
		{
			EntityID: "already-journaled", Version: 3,
			UpdatedAt: &now,
		},
	}

	mutations, baseline, _, _, err := workspaceReconciliationMutations(
		"workspace", since, items, heads,
	)
	if err != nil {
		t.Fatalf("collect reconciliation mutations: %v", err)
	}

	if len(mutations) != 2 {
		t.Fatalf("reconciliation mutations = %#v, want two refetches", mutations)
	}

	if mutations[0].entityID != "missed-update" || mutations[0].version != 2 ||
		mutations[0].operation != "refetch" {
		t.Errorf("missed update mutation = %#v", mutations[0])
	}

	if mutations[1].entityID != "recent-legacy-create" || mutations[1].version != 1 ||
		mutations[1].operation != "refetch" {
		t.Errorf("recent legacy creation mutation = %#v", mutations[1])
	}

	if len(baseline) != 1 || baseline[0].ID != "legacy-baseline" {
		t.Errorf("legacy baseline items = %#v, want only the old untracked item", baseline)
	}
}

func TestWorkspaceReconciliationRevokesOnlyMissingNonRevokedHeads(t *testing.T) {
	heads := []syncItemHeadDTO{
		{EntityID: "moved", Version: 4},
		{EntityID: "already-revoked", Version: 2, ScopeRevoked: true},
		{EntityID: "still-present", Version: 7},
	}
	current := map[string]syncItemStateDTO{
		"still-present": {ID: "still-present", Version: 7},
	}

	missing := missingWorkspaceItems(heads, current)
	if len(missing) != 1 || missing[0] != "moved" {
		t.Fatalf("missing workspace items = %v, want only moved", missing)
	}
}
