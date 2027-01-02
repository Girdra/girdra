package portal

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type memoryViews map[string]productivity.SavedView

func (m memoryViews) GetView(_ context.Context, _, id string) (productivity.SavedView, error) {
	view, ok := m[id]
	if !ok {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	return view, nil
}

func listView(config productivity.ViewConfiguration) productivity.SavedView {
	if config.Kind == "" {
		config.Kind = productivity.ViewList
	}

	config.ListIDs = []string{"l1"}

	return productivity.SavedView{ID: "v1", Name: "View v1", Configuration: &config}
}

func viewFixture(views memoryViews) (*Service, context.Context) {
	service, _ := fixture()
	service.EnableViews(views)

	return service, context.Background()
}

func TestSharedViewNarrowsAndSortsThePublishedItemsOnly(t *testing.T) {
	views := memoryViews{"v1": listView(productivity.ViewConfiguration{
		Kind:    productivity.ViewBoard,
		Filters: []productivity.ViewFilter{{Field: "type", Operator: "in", Values: []string{"Feature", "Bug"}}},
		Sorts:   []productivity.ViewSort{{Field: "title", Direction: "desc"}},
	})}
	service, ctx := viewFixture(views)

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, ShowClosed: true, ViewIDs: []string{"v1"},
	}); err != nil {
		t.Fatal(err)
	}

	lists, err := service.Lists(ctx, "owner")
	if err != nil || len(lists) != 1 || len(lists[0].Views) != 1 || lists[0].Views[0].Kind != "board" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}

	page, err := service.ItemsPageSorted(ctx, "owner", "l1", "", "v1", false, 0, "")
	if err != nil || len(page.Items) != 2 || page.Items[0].Title != "Public" || page.Items[1].Title != "Fixed" {
		t.Fatalf("items = %+v, %v: the pending request stays out and the order follows the view", page.Items, err)
	}
}

func TestAViewThatIsNotSharedAnswersNotFound(t *testing.T) {
	views := memoryViews{"v1": listView(productivity.ViewConfiguration{})}
	service, ctx := viewFixture(views)

	if _, err := service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true}); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"v1", "unknown"} {
		if _, err := service.ItemsPageSorted(
			ctx,
			"owner",
			"l1",
			"",
			id,
			false,
			0,
			"",
		); !errors.Is(
			err,
			domain.ErrNotFound,
		) {
			t.Fatalf("view %q error = %v, want not found", id, err)
		}
	}
}

func TestAViewCanFilterAndSortOnWhatThePortalDoesNotPublish(t *testing.T) {
	due := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	views := memoryViews{"v1": listView(productivity.ViewConfiguration{
		Kind:    productivity.ViewCalendar,
		Filters: []productivity.ViewFilter{{Field: "assignees", Operator: "in", Values: []string{"alice"}}},
		Sorts:   []productivity.ViewSort{{Field: "dueAt", Direction: "desc"}},
	})}
	service, ctx := viewFixture(views)

	catalog, ok := service.catalog.(*memoryCatalog)
	if !ok {
		t.Fatal("unexpected catalog")
	}

	catalog.items[0].Assignees = []string{"alice"}
	catalog.items[0].DueAt = &due
	catalog.items[2].Assignees = []string{"alice"}

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, ShowClosed: true, ViewIDs: []string{"v1"},
	}); err != nil {
		t.Fatalf("a view may read what the portal does not publish: %v", err)
	}

	lists, _ := service.Lists(ctx, "owner")
	if len(lists[0].Views) != 1 || lists[0].Views[0].Kind != "list" {
		t.Fatalf("views = %+v, want a calendar read as a list", lists[0].Views)
	}

	page, err := service.ItemsPageSorted(ctx, "owner", "l1", "", "v1", false, 0, "")
	if err != nil || len(page.Items) != 2 || page.Items[0].Title != "Public" || page.Items[1].Title != "Fixed" {
		t.Fatalf("items = %+v, %v: filtered by assignee, latest due date first", page.Items, err)
	}

	if page.Items[0].Description != "" || len(page.Items[0].Fields) != 0 {
		t.Fatalf("item = %+v: what the view reads is not returned", page.Items[0])
	}
}

func TestAViewEditedAfterSharingAppliesAtOnceAndAnArchivedOneIsHidden(t *testing.T) {
	views := memoryViews{"v1": listView(productivity.ViewConfiguration{})}
	service, ctx := viewFixture(views)

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindSpace, ID: "s1", Published: true, ViewIDs: []string{"v1"},
	}); err != nil {
		t.Fatal(err)
	}

	views["v1"] = listView(productivity.ViewConfiguration{
		Filters: []productivity.ViewFilter{{Field: "title", Operator: "contains", Values: []string{"nothing"}}},
	})

	page, err := service.ItemsPageSorted(ctx, "owner", "l1", "", "v1", false, 0, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("items = %+v, %v: the new filter applies", page.Items, err)
	}

	archived := listView(productivity.ViewConfiguration{})
	archived.ArchivedAt = ptrTime(time.Now())
	views["v1"] = archived

	if _, err = service.ItemsPageSorted(
		ctx,
		"owner",
		"l1",
		"",
		"v1",
		false,
		0,
		"",
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("error = %v, want not found", err)
	}

	if lists, _ := service.Lists(ctx, "owner"); len(lists) == 0 || len(lists[0].Views) != 0 {
		t.Fatalf("lists = %+v, want no shared view left", lists)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }

func TestAViewFiltersOnTheVotes(t *testing.T) {
	views := memoryViews{"v1": listView(productivity.ViewConfiguration{
		Filters: []productivity.ViewFilter{{Field: "portalVotes", Operator: "at-least", Values: []string{"1"}}},
	})}
	service, ctx := viewFixture(views)
	service.EnableEngagement(&memoryEngagement{values: map[string]Engagement{}})

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, AcceptRequests: true, ViewIDs: []string{"v1"},
	}); err != nil {
		t.Fatal(err)
	}

	if page, err := service.ItemsPageSorted(
		ctx,
		"owner",
		"l1",
		"",
		"v1",
		false,
		0,
		"",
	); err != nil ||
		len(page.Items) != 0 {
		t.Fatalf("items = %+v, %v: nobody voted yet", page.Items, err)
	}

	if _, err := service.Vote(ctx, "owner", Voter{ID: "visitor"}, "i1"); err != nil {
		t.Fatal(err)
	}

	if page, err := service.ItemsPageSorted(
		ctx,
		"owner",
		"l1",
		"",
		"v1",
		false,
		0,
		"",
	); err != nil ||
		len(page.Items) != 1 {
		t.Fatalf("items = %+v, %v: the voted item passes", page.Items, err)
	}
}

func TestAViewOfAnotherListIsRefused(t *testing.T) {
	view := listView(productivity.ViewConfiguration{})
	view.Configuration.ListIDs = []string{"l2"}
	service, ctx := viewFixture(memoryViews{"v1": view})

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, ViewIDs: []string{"v1"},
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("error = %v, want invalid", err)
	}
}

func TestSharedViewSortsOnAPublishedField(t *testing.T) {
	service, ctx := viewFixture(nil)
	catalog, ok := service.catalog.(*memoryCatalog)

	if !ok {
		t.Fatal("unexpected catalog")
	}

	catalog.fields = []productivity.FieldDefinition{
		{ID: "f9", ListID: "l1", Name: "Size", Type: productivity.FieldNumber},
	}
	catalog.items[0].Fields = map[string]productivity.CustomValue{"f9": numberValue(10)}
	catalog.items[2].Fields = map[string]productivity.CustomValue{"f9": numberValue(9)}

	service.EnableViews(memoryViews{"v1": listView(productivity.ViewConfiguration{
		Sorts: []productivity.ViewSort{{Field: "field:f9", Direction: "asc"}},
	})})

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, ShowClosed: true, FieldIDs: []string{"f9"}, ViewIDs: []string{"v1"},
	}); err != nil {
		t.Fatal(err)
	}

	page, err := service.ItemsPageSorted(ctx, "owner", "l1", "", "v1", false, 0, "")
	if err != nil || len(page.Items) != 2 || page.Items[0].Title != "Fixed" {
		t.Fatalf("items = %+v, %v: 9 comes before 10", page.Items, err)
	}
}

func numberValue(value float64) productivity.CustomValue {
	return productivity.CustomValue{Type: productivity.FieldNumber, Number: &value}
}
