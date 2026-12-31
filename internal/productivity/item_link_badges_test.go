package productivity

import (
	"context"
	"testing"
	"time"
)

type dependencyNotifierSpy struct{ events []ItemDependencyEvent }

func (s *dependencyNotifierSpy) NotifyItemDependencyResolved(_ context.Context, event ItemDependencyEvent) error {
	s.events = append(s.events, event)

	return nil
}

func newDependencyService(t *testing.T) (*OrganizationService, *itemLinksMemory, *dependencyNotifierSpy) {
	t.Helper()

	service, repository := newItemLinksService()
	for _, id := range []string{"one", "two"} {
		repository.lists[id] = OrganizationList{ID: id, OwnerID: "owner", SpaceID: "space", Name: id}
	}

	for id, item := range repository.items {
		if item.Version == 0 {
			item.Version = 1
		}

		item.Type = "task"

		if item.Status == "" || item.Status == "To do" {
			item.Status = "Not started"
		}

		repository.items[id] = item
	}

	spy := &dependencyNotifierSpy{}
	service.SetDependencyNotifier(spy)

	ctx := context.Background()
	for _, link := range []struct {
		from string
		link ItemLink
	}{
		{"a", ItemLink{Kind: ItemLinkBlocks, TargetItemID: "b"}},
		{"c", ItemLink{Kind: ItemLinkBlocks, TargetItemID: "b"}},
		{"a", ItemLink{Kind: ItemLinkRelated, TargetItemID: "c"}},
	} {
		if _, err := service.CreateItemLink(ctx, "owner", link.from, link.link); err != nil {
			t.Fatal(err)
		}
	}

	return service, repository, spy
}

func TestItemLinkBadgesCountOpenBlockersAndRelations(t *testing.T) {
	service, repository, _ := newDependencyService(t)
	ctx := context.Background()

	badges, err := service.ListItemLinkBadges(ctx, "owner", "two", []string{"b", "c"})
	if err != nil {
		t.Fatal(err)
	}

	if badges["b"] != (ItemLinkBadge{BlockedBy: 2}) ||
		badges["c"] != (ItemLinkBadge{Related: 1, Blocking: 1}) {
		t.Fatalf("badges inattendus: %+v", badges)
	}

	// A completed blocker no longer blocks; an archived item disappears from relations.
	done := repository.items["a"]
	done.Status = "Closed"
	repository.items["a"] = done

	archived := repository.items["c"]
	archivedAt := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	archived.ArchivedAt = &archivedAt
	repository.items["c"] = archived

	badges, err = service.ListItemLinkBadges(ctx, "owner", "two", []string{"b"})
	if err != nil {
		t.Fatal(err)
	}

	if badges["b"] != (ItemLinkBadge{}) {
		t.Fatalf("b should be unblocked: %+v", badges["b"])
	}

	badges, err = service.ListItemLinkBadges(ctx, "owner", "one", []string{"a"})
	if err != nil || badges["a"] != (ItemLinkBadge{}) {
		t.Fatalf("relation to an archived item was counted: %+v err=%v", badges["a"], err)
	}

	if _, err = service.ListItemLinkBadges(ctx, "owner", "one", []string{"b"}); err == nil {
		t.Fatal("an item outside the list must be refused")
	}
}

func TestCompletingBlockerNotifiesDependentOnce(t *testing.T) {
	service, repository, spy := newDependencyService(t)
	ctx := context.Background()

	blocker := repository.items["a"]
	blocker.Status = "In progress"

	updated, err := service.UpdateItem(ctx, blocker)
	if err != nil {
		t.Fatal(err)
	}

	if len(spy.events) != 0 {
		t.Fatalf("notification without completion: %+v", spy.events)
	}

	updated.Status = "Closed"
	if _, err = service.UpdateItem(ctx, updated); err != nil {
		t.Fatal(err)
	}

	if len(spy.events) != 1 {
		t.Fatalf("expected one notification, got %+v", spy.events)
	}

	event := spy.events[0]
	if event.Dependent.ID != "b" || event.Blocker.ID != "a" || event.Remaining != 1 ||
		event.WorkspaceID != "space" || event.OwnerID != "owner" {
		t.Fatalf("unexpected event: %+v", event)
	}

	// A later change to an already completed item does not send another notification.
	closed := repository.items["a"]

	closed.Title = "Updated"
	if _, err = service.UpdateItem(ctx, closed); err != nil {
		t.Fatal(err)
	}

	if len(spy.events) != 1 {
		t.Fatalf("duplicate notification: %+v", spy.events)
	}
}
