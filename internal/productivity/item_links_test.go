package productivity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type itemLinksClock struct{ now time.Time }

func (c itemLinksClock) Now() time.Time { return c.now }

type itemLinksMemory struct {
	*organizationMemory
	links   map[string]ItemLink
	cycleMu sync.Mutex
	linksMu sync.RWMutex
}

func (m *itemLinksMemory) CreateItemLink(_ context.Context, link ItemLink) error {
	m.linksMu.Lock()
	defer m.linksMu.Unlock()

	for _, current := range m.links {
		if current.OwnerID == link.OwnerID && current.ItemID == link.ItemID &&
			current.TargetItemID == link.TargetItemID && current.Kind == link.Kind &&
			current.ArchivedAt == nil {
			return domain.ErrConflict
		}
	}

	m.links[link.ID] = link

	return nil
}

func (m *itemLinksMemory) CreateItemLinkWithCycleCheck(
	ctx context.Context,
	link ItemLink,
	validate func(context.Context) error,
) error {
	m.cycleMu.Lock()
	defer m.cycleMu.Unlock()

	if err := validate(ctx); err != nil {
		return err
	}

	return m.CreateItemLink(ctx, link)
}

func (m *itemLinksMemory) UpdateItemLinkWithCycleCheck(
	ctx context.Context,
	link ItemLink,
	version uint64,
	validate func(context.Context) error,
) error {
	m.cycleMu.Lock()
	defer m.cycleMu.Unlock()

	if err := validate(ctx); err != nil {
		return err
	}

	return m.UpdateItemLink(ctx, link, version)
}

func (m *itemLinksMemory) GetItemLink(_ context.Context, owner, id string) (ItemLink, error) {
	m.linksMu.RLock()
	defer m.linksMu.RUnlock()

	link, ok := m.links[id]
	if !ok || link.OwnerID != owner {
		return ItemLink{}, domain.ErrNotFound
	}

	return link, nil
}

func (m *itemLinksMemory) ListItemLinks(_ context.Context, owner, itemID string) ([]ItemLink, error) {
	m.linksMu.RLock()
	defer m.linksMu.RUnlock()

	result := []ItemLink{}

	for _, link := range m.links {
		if link.OwnerID != owner || link.ArchivedAt != nil ||
			(link.ItemID != itemID && link.TargetItemID != itemID) {
			continue
		}

		if link.ItemID != itemID {
			link.Inverse = true
			link.ItemID, link.TargetItemID = itemID, link.ItemID
		}

		result = append(result, link)
	}

	return result, nil
}

func (m *itemLinksMemory) ListItemLinkHistory(
	_ context.Context, owner, itemID string,
) ([]ItemLinkHistory, error) {
	m.linksMu.RLock()
	defer m.linksMu.RUnlock()

	result := []ItemLinkHistory{}

	for _, link := range m.links {
		if link.OwnerID == owner && (link.ItemID == itemID || link.TargetItemID == itemID) {
			result = append(result, link.History...)
		}
	}

	return result, nil
}

func (m *itemLinksMemory) ListBlockingItemLinks(_ context.Context, owner string) ([]ItemLink, error) {
	m.linksMu.RLock()
	defer m.linksMu.RUnlock()

	result := []ItemLink{}

	for _, link := range m.links {
		if link.OwnerID == owner && link.Kind == ItemLinkBlocks && link.ArchivedAt == nil {
			result = append(result, link)
		}
	}

	return result, nil
}

func (m *itemLinksMemory) UpdateItemLink(
	_ context.Context, link ItemLink, expected uint64,
) error {
	m.linksMu.Lock()
	defer m.linksMu.Unlock()

	current, ok := m.links[link.ID]
	if !ok || current.OwnerID != link.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version != expected {
		return domain.ErrConflict
	}

	m.links[link.ID] = link

	return nil
}

func newItemLinksService() (*OrganizationService, *itemLinksMemory) {
	repository := &itemLinksMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{
				"a": {
					ID:       "a",
					PublicID: "HS-1",
					OwnerID:  "owner",
					ListID:   "one",
					Title:    "A",
					Status:   "To do",
				},
				"b": {
					ID:       "b",
					PublicID: "HS-2",
					OwnerID:  "owner",
					ListID:   "two",
					Title:    "B",
					Status:   "En cours",
				},
				"c":           {ID: "c", OwnerID: "owner", ListID: "two", Title: "C"},
				"other-owner": {ID: "other-owner", OwnerID: "other", ListID: "two", Title: "Private"},
			},
		},
		links: map[string]ItemLink{},
	}
	service := NewOrganizationService(repository, itemLinksClock{now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})

	return service, repository
}

func TestItemLinksAreReciprocalAndOptimisticallyArchived(t *testing.T) {
	service, repository := newItemLinksService()
	ctx := context.Background()

	created, err := service.CreateItemLink(ctx, "owner", "a", ItemLink{
		Kind: ItemLinkRelated, TargetItemID: "b",
	})
	if err != nil {
		t.Fatal(err)
	}

	reverse, err := service.ListItemLinks(ctx, "owner", "b")
	if err != nil || len(reverse) != 1 || !reverse[0].Inverse || reverse[0].TargetItemID != "a" {
		t.Fatalf("lien inverse = %+v, erreur = %v", reverse, err)
	}

	archivedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	target := repository.items["b"]
	target.ArchivedAt = &archivedAt
	repository.items["b"] = target

	archivedTarget, err := service.ListItemLinks(ctx, "owner", "a")
	if err != nil || len(archivedTarget) != 1 || archivedTarget[0].Target == nil ||
		!archivedTarget[0].Target.Archived || archivedTarget[0].Target.Title != "B" {
		t.Fatalf("archived target is unreadable: %+v, %v", archivedTarget, err)
	}

	delete(repository.items, "b")

	deletedTarget, err := service.ListItemLinks(ctx, "owner", "a")
	if err != nil || len(deletedTarget) != 1 || deletedTarget[0].Target == nil ||
		!deletedTarget[0].Target.Archived || deletedTarget[0].Target.Title != "B" {
		t.Fatalf("deleted target label was lost: %+v, %v", deletedTarget, err)
	}

	if _, err = service.ArchiveItemLink(ctx, "owner", "a", created.ID, 0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("version manquante = %v, attendu conflit", err)
	}

	if _, err = service.ArchiveItemLink(ctx, "owner", "a", created.ID, created.Version); err != nil {
		t.Fatal(err)
	}

	history, err := service.ListItemLinkHistory(ctx, "owner", "a")
	if err != nil || len(history) != 2 || history[0].Action != "created" || history[1].Action != "removed" {
		t.Fatalf("historique des liens = %+v, erreur = %v", history, err)
	}

	if links, err := service.ListItemLinks(ctx, "owner", "a"); err != nil || len(links) != 0 {
		t.Fatalf("archived link is still visible: %+v, %v", links, err)
	}
}

func TestItemLinksRejectSelfCrossOwnerDuplicatesAndInvalidURL(t *testing.T) {
	service, _ := newItemLinksService()

	ctx := context.Background()
	for _, link := range []ItemLink{
		{Kind: ItemLinkRelated, TargetItemID: "a"},
		{Kind: ItemLinkRelated, TargetItemID: "other-owner"},
		{Kind: ItemLinkWeb, URL: "javascript:alert(1)"},
		{Kind: ItemLinkWeb, URL: "https://user@example.com"},
		{Kind: ItemLinkWeb, URL: "https://example.com/page?access_token=private"},
	} {
		if _, err := service.CreateItemLink(ctx, "owner", "a", link); !errors.Is(err, domain.ErrInvalid) &&
			!errors.Is(err, domain.ErrNotFound) {
			t.Errorf("invalid link was accepted (%+v): %v", link, err)
		}
	}

	created, err := service.CreateItemLink(ctx, "owner", "a", ItemLink{Kind: ItemLinkRelated, TargetItemID: "b"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.CreateItemLink(
		ctx,
		"owner",
		"a",
		ItemLink{Kind: ItemLinkRelated, TargetItemID: "b"},
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("duplicate was accepted: %v", err)
	}

	if created.Version != 1 {
		t.Fatalf("version initiale = %d", created.Version)
	}
}

func TestBlockingItemLinksRejectCycles(t *testing.T) {
	service, _ := newItemLinksService()

	ctx := context.Background()
	if _, err := service.CreateItemLink(
		ctx,
		"owner",
		"a",
		ItemLink{Kind: ItemLinkBlocks, TargetItemID: "b"},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CreateItemLink(
		ctx,
		"owner",
		"b",
		ItemLink{Kind: ItemLinkBlocks, TargetItemID: "c"},
	); err != nil {
		t.Fatal(err)
	}

	_, err := service.CreateItemLink(ctx, "owner", "c", ItemLink{Kind: ItemLinkBlocks, TargetItemID: "a"})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("cycle was accepted: error=%v", err)
	}

	// “a blocked by c” describes the same cycle from a’s perspective.
	_, err = service.CreateItemLink(
		ctx, "owner", "a", ItemLink{Kind: ItemLinkBlocks, TargetItemID: "c", Inverse: true},
	)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("reverse cycle was accepted: error=%v", err)
	}
}

func TestConcurrentOppositeBlockingLinksRejectOneCycle(t *testing.T) {
	service, _ := newItemLinksService()
	ctx := context.Background()

	start := make(chan struct{})
	results := make(chan error, 2)

	var workers sync.WaitGroup

	for _, pair := range [][2]string{{"a", "b"}, {"b", "a"}} {
		pair := pair

		workers.Add(1)
		go func() {
			defer workers.Done()

			<-start

			_, err := service.CreateItemLink(ctx, "owner", pair[0], ItemLink{
				Kind: ItemLinkBlocks, TargetItemID: pair[1],
			})
			results <- err
		}()
	}

	close(start)
	workers.Wait()
	close(results)

	succeeded, rejected := 0, 0

	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, domain.ErrInvalid):
			rejected++
		default:
			t.Fatalf("concurrent dependency creation failed unexpectedly: %v", err)
		}
	}

	if succeeded != 1 || rejected != 1 {
		t.Fatalf("successes = %d, cycle rejections = %d, want one each", succeeded, rejected)
	}
}
