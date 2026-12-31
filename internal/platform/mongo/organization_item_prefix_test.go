package mongo

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestItemPrefixSequencesSharedAndConcurrent(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repo := &ProductivityRepository{db: db}
	if err := repo.CreateItemPrefix(ctx, "owner", "JWT"); err != nil {
		t.Fatal(err)
	}

	if err := repo.CreateItemPrefix(ctx, "owner", "JWT"); err != nil {
		t.Fatal(err)
	}

	if exists, err := repo.HasItemPrefix(ctx, "other", "JWT"); err != nil || exists {
		t.Fatalf("other owner inherited namespace: %v, %v", exists, err)
	}

	const total = 24

	ids := make(chan string, total)
	errs := make(chan error, total)

	var wg sync.WaitGroup
	for range total {
		wg.Add(1)
		go func() {
			defer wg.Done()

			id, err := repo.NextItemPublicIDForPrefix(context.Background(), "owner", "JWT")
			if err != nil {
				errs <- err

				return
			}

			ids <- id
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatal(err)
	}

	close(ids)

	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate %s", id)
		}

		seen[id] = true
	}

	for n := 1; n <= total; n++ {
		if !seen[fmt.Sprintf("JWT-%d", n)] {
			t.Fatalf("missing JWT-%d", n)
		}
	}

	if err := repo.CreateItemPrefix(ctx, "owner", "HS"); err != nil {
		t.Fatal(err)
	}

	hs, err := repo.NextItemPublicIDForPrefix(ctx, "owner", "HS")
	if err != nil || hs != "HS-1" {
		t.Fatalf("legacy sequence %s: %v", hs, err)
	}

	var row struct {
		Last int64 `bson:"last"`
	}
	if err = db.DB.Collection(organizationItemPublicIDSequenceCollection).FindOne(ctx,
		bson.M{"_id": itemPrefixSequenceKey("owner", "JWT")}).Decode(&row); err != nil || row.Last != total {
		t.Fatalf("persisted sequence %+v: %v", row, err)
	}
}
