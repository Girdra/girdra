package mongo

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/portal"
)

// Twenty parallel calls of one visitor leave one vote: the unique key of the
// store decides, not a read before the write.
func TestAVisitorVotesOnceEvenWhenTheCallsRace(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewPortalEngagementRepository(db)
	owner, item := "engagement-owner", "engagement-item"

	var (
		wg      sync.WaitGroup
		created atomic.Int32
	)

	for range 20 {
		wg.Go(func() {
			ok, err := repo.Add(ctx, owner, portal.Engagement{
				ID:   "vote|" + item + "|v1|",
				Kind: portal.KindVote, ItemID: item, TargetID: item, VisitorID: "v1", CreatedAt: time.Now().UTC(),
			})
			if err != nil {
				t.Error(err)
			}

			if ok {
				created.Add(1)
			}
		})
	}

	wg.Wait()

	counts, err := repo.VoteCounts(ctx, owner, []string{item})
	if err != nil || counts[item] != 1 || created.Load() != 1 {
		t.Fatalf("votes = %v (%d created), %v: want exactly one", counts, created.Load(), err)
	}

	if _, err = repo.Add(ctx, owner, portal.Engagement{
		ID: "vote|" + item + "|v2|", Kind: portal.KindVote, ItemID: item, TargetID: item, VisitorID: "v2",
	}); err != nil {
		t.Fatal(err)
	}

	if counts, err = repo.VoteCounts(ctx, owner, []string{item}); err != nil || counts[item] != 2 {
		t.Fatalf("votes = %v, %v: want two visitors", counts, err)
	}

	if removed, err := repo.Remove(ctx, owner, "vote|"+item+"|v1|"); err != nil || !removed {
		t.Fatalf("remove = %v, %v", removed, err)
	}

	if voted, err := repo.VotesOf(ctx, owner, "v1", []string{item}); err != nil || len(voted) != 0 {
		t.Fatalf("voted = %v, %v", voted, err)
	}
}
