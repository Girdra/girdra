package productivity

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

type intakeGuard struct{ enabled bool }

func (g intakeGuard) PortalIntakeEnabled(context.Context, string, string) bool { return g.enabled }

func requestFixture() (*OrganizationService, *organizationMemory) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Roadmap", Domain: "follow_up_list", Version: 1,
			Visibility: VisibilityPrivate,
			Statuses: []ListStatus{
				{ID: "default:todo", Name: "Backlog", Group: StatusActive},
				{ID: "default:done", Name: "Closed", Group: StatusClosed},
			},
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}

	return NewOrganizationService(repo, organizationTestClock{}), repo
}

func TestPortalRequestStartsPendingWhateverTheCallerSends(t *testing.T) {
	service, repo := requestFixture()
	ctx := context.Background()

	item, err := service.CreatePortalRequest(ctx, "owner", "list", Item{
		Type: "Feature", Title: "Dark mode", Status: "Closed", Assignees: []string{"someone"},
	})
	if err != nil {
		t.Fatal(err)
	}

	list := repo.lists["list"]

	name, ok := list.PendingStatusName()
	if !ok || item.Status != name || item.Status == "Closed" {
		t.Fatalf("status = %q, pending = %q: the service must force the pending status", item.Status, name)
	}

	if item.Provenance != PortalRequestProvenance || len(item.Assignees) != 0 {
		t.Fatalf("a request must carry nothing the visitor chose: %+v", item)
	}

	again, err := service.EnsurePortalPendingStatus(ctx, "owner", "list")
	if err != nil || len(again.Statuses) != 3 {
		t.Fatalf("the pending status must be added once: %+v, %v", again.Statuses, err)
	}
}

func TestPendingRequestsAreLeftOutUnlessAsked(t *testing.T) {
	service, _ := requestFixture()
	ctx := context.Background()

	if _, err := service.CreateItem(ctx, "owner", "list", Item{Type: "Feature", Title: "Known"}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CreatePortalRequest(ctx, "owner", "list", Item{Type: "Feature", Title: "Asked"}); err != nil {
		t.Fatal(err)
	}

	items, err := service.ListItems(ctx, "owner", "list", OrganizationFilter{})
	if err != nil || len(items) != 1 || items[0].Title != "Known" {
		t.Fatalf("usual listing = %+v, %v: a pending request must not appear", items, err)
	}

	items, err = service.ListItems(ctx, "owner", "list", OrganizationFilter{IncludePending: true})
	if err != nil || len(items) != 2 {
		t.Fatalf("explicit listing = %+v, %v", items, err)
	}
}

func TestPendingStatusIsLeftOnlyThroughModeration(t *testing.T) {
	service, repo := requestFixture()
	ctx := context.Background()

	item, err := service.CreatePortalRequest(ctx, "owner", "list", Item{Type: "Feature", Title: "Asked"})
	if err != nil {
		t.Fatal(err)
	}

	moved := item
	moved.Status = "Backlog"

	if _, err = service.UpdateItem(ctx, moved); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a plain update left the pending status: %v", err)
	}

	known, err := service.CreateItem(ctx, "owner", "list", Item{Type: "Feature", Title: "Known"})
	if err != nil {
		t.Fatal(err)
	}

	known.Status, _ = repo.lists["list"].PendingStatusName()
	if _, err = service.UpdateItem(ctx, known); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a plain update entered the pending status: %v", err)
	}

	accepted, err := service.ModeratePortalRequest(ctx, "owner", item.ID, "Backlog")
	if err != nil || accepted.Status != "Backlog" {
		t.Fatalf("moderation = %+v, %v", accepted, err)
	}

	if tags := accepted.Fields[standardTagsFieldID("list")]; !slices.Contains(tags.Options, CommunityTag) {
		t.Fatalf("an accepted request must carry the community tag: %+v", accepted.Fields)
	}

	if _, err = service.ModeratePortalRequest(ctx, "owner", item.ID, "Closed"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("moderating twice error = %v, want invalid", err)
	}
}

func TestPendingStatusStaysWhileItIsNeeded(t *testing.T) {
	service, repo := requestFixture()
	ctx := context.Background()

	if _, err := service.CreatePortalRequest(ctx, "owner", "list", Item{Type: "Feature", Title: "Asked"}); err != nil {
		t.Fatal(err)
	}

	without := func() OrganizationList {
		list := repo.lists["list"]
		list.Statuses = slices.DeleteFunc(slices.Clone(list.Statuses), func(s ListStatus) bool {
			return s.ID == PortalPendingStatusID
		})

		return list
	}

	if _, err := service.UpdateList(ctx, without()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("removing the status while a request waits: %v", err)
	}

	// Renaming the label is harmless: the status is known by its identifier.
	renamed := repo.lists["list"]
	renamed.Statuses = slices.Clone(renamed.Statuses)

	for i := range renamed.Statuses {
		if renamed.Statuses[i].ID == PortalPendingStatusID {
			renamed.Statuses[i].Name = "To review"
		}
	}

	if _, err := service.UpdateList(ctx, renamed); err != nil {
		t.Fatalf("renaming the status: %v", err)
	}

	items, _ := service.ListItems(ctx, "owner", "list", OrganizationFilter{})
	if len(items) != 0 {
		t.Fatalf("a renamed pending status must stay hidden: %+v", items)
	}

	for id, item := range repo.items {
		if err := item.ArchiveAt(organizationTestClock{}.Now()); err != nil {
			t.Fatal(err)
		}

		repo.items[id] = item
	}

	service.SetPortalIntakeGuard(intakeGuard{enabled: true})

	if _, err := service.UpdateList(ctx, without()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("removing the status while the portal accepts requests: %v", err)
	}

	service.SetPortalIntakeGuard(intakeGuard{enabled: false})

	if _, err := service.UpdateList(ctx, without()); err != nil {
		t.Fatalf("removing the status once nothing needs it: %v", err)
	}
}

func TestPendingStatusCannotBeRenamedWhileThePortalAcceptsRequests(t *testing.T) {
	service, repo := requestFixture()
	ctx := context.Background()

	if _, err := service.CreatePortalRequest(ctx, "owner", "list", Item{Type: "Feature", Title: "Asked"}); err != nil {
		t.Fatal(err)
	}

	rename := func() OrganizationList {
		list := repo.lists["list"]
		list.Statuses = slices.Clone(list.Statuses)

		for i := range list.Statuses {
			if list.Statuses[i].ID == PortalPendingStatusID {
				list.Statuses[i].Name = "To review"
			}
		}

		return list
	}

	service.SetPortalIntakeGuard(intakeGuard{enabled: true})

	if _, err := service.UpdateList(ctx, rename()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("renaming the status while the portal accepts requests: %v", err)
	}

	service.SetPortalIntakeGuard(intakeGuard{enabled: false})

	if _, err := service.UpdateList(ctx, rename()); err != nil {
		t.Fatalf("renaming once the portal takes no request: %v", err)
	}
}
