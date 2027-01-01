package mongo

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/starter"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type starterFixture struct {
	db            *Database
	repository    *StarterRepository
	service       *starter.Service
	organization  *productivity.OrganizationService
	configuration *productivity.ConfigurationService
	views         *productivity.Service
}

func newStarterFixture(t *testing.T) (starterFixture, context.Context) {
	t.Helper()

	db, ctx, cleanup := migrationIntegrationDatabase(t)
	t.Cleanup(cleanup)

	if err := startOn(t, ctx, db); err != nil {
		t.Fatal(err)
	}

	clock := domain.UTCClock{}
	repository := NewProductivityRepository(db)
	fixture := starterFixture{
		db: db, repository: NewStarterRepository(db),
		organization:  productivity.NewOrganizationService(repository, clock),
		configuration: productivity.NewConfigurationService(repository, clock),
		views:         productivity.NewService(repository, repository, clock),
	}
	fixture.service = newStarterService(db)

	return fixture, ctx
}

func newStarterService(db *Database) *starter.Service {
	clock, repository := domain.UTCClock{}, NewProductivityRepository(db)

	return starter.NewService(
		NewStarterRepository(db),
		productivity.NewOrganizationService(repository, clock),
		productivity.NewConfigurationService(repository, clock),
		productivity.NewService(repository, repository, clock),
		clock,
	)
}

// counts reads the collections that an installation writes.
func (f starterFixture) counts(t *testing.T, ctx context.Context) map[string]int64 {
	t.Helper()

	counts := map[string]int64{}

	for _, name := range []string{
		"organization_spaces", "organization_lists", "organization_task_types", "organization_item_templates",
		"organization_field_definitions", "saved_views", "organization_items",
	} {
		count, err := f.db.DB.Collection(name).CountDocuments(ctx, bson.M{})
		if err != nil {
			t.Fatal(err)
		}

		counts[name] = count
	}

	return counts
}

func (f starterFixture) items(t *testing.T, ctx context.Context, listID string) map[string]productivity.Item {
	t.Helper()

	items, err := f.organization.ListItems(ctx, "owner", listID, productivity.OrganizationFilter{})
	if err != nil {
		t.Fatal(err)
	}

	byTitle := map[string]productivity.Item{}
	for _, item := range items {
		byTitle[item.Title] = item
	}

	return byTitle
}

func TestMongoStarterContentIsInstalledOnceByConcurrentCalls(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	const calls = 6

	results := make([]starter.Result, calls)
	errs := make([]error, calls)

	var wg sync.WaitGroup
	for i := range calls {
		wg.Go(func() {
			results[i], errs[i] = fixture.service.Install(ctx, "owner", starter.Options{SampleData: true})
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}

	result := results[0]
	if result.SpaceID == "" || result.ListID == "" || result.SampleItems != 5 {
		t.Fatalf("result = %+v", result)
	}

	for _, other := range results {
		if other != result {
			t.Fatalf("results differ: %+v and %+v", result, other)
		}
	}

	want := map[string]int64{
		"organization_spaces": 1, "organization_lists": 1, "organization_task_types": 2,
		"organization_item_templates": 1, "organization_field_definitions": 1, "saved_views": 3,
		"organization_items": 5,
	}
	for name, count := range fixture.counts(t, ctx) {
		if count != want[name] {
			t.Errorf("%s: %d documents, want %d", name, count, want[name])
		}
	}

	list, err := fixture.organization.GetList(ctx, "owner", result.ListID)
	if err != nil || list.Name != "Tasks" || list.ItemPrefix != "TASK" || len(list.Commands) != 1 ||
		!slices.Equal(statusNames(list.Statuses), []string{"Not started", "In progress", "Closed"}) {
		t.Fatalf("list = %+v, %v", list, err)
	}

	field, err := fixture.organization.GetField(ctx, "owner", productivity.StandardPriorityFieldID(list.ID))
	if err != nil || field.Name != "Priority" ||
		!slices.Equal(field.Options, []string{"Urgent", "High", "Normal", "Low"}) {
		t.Fatalf("priority = %+v, %v", field, err)
	}

	items := fixture.items(t, ctx, list.ID)
	project, booking, done := items["Plan a weekend trip"], items["Book the train tickets"], items["Choose the destination"]

	if project.Type != "Project" || booking.Type != "Task" || booking.ParentID != project.ID ||
		booking.Status != "In progress" || booking.Fields[field.ID].Option != "High" || booking.DueAt == nil ||
		done.Status != "Closed" || done.CompletedAt == nil {
		t.Fatalf("samples = %+v", items)
	}
}

func TestMongoStarterContentPreservesWhatTheUserChanged(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	installed, err := fixture.service.Install(ctx, "owner", starter.Options{})
	if err != nil || installed.SampleItems != 0 {
		t.Fatalf("installed = %+v, %v", installed, err)
	}

	list, err := fixture.organization.GetList(ctx, "owner", installed.ListID)
	if err != nil {
		t.Fatal(err)
	}

	list.Name, list.Commands = "Mine", []productivity.ListCommand{}
	list.Statuses[0].Name = "Someday"

	if list, err = fixture.organization.UpdateList(ctx, list); err != nil {
		t.Fatal(err)
	}

	types, err := fixture.configuration.ListTaskTypes(ctx, "owner", installed.SpaceID, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, value := range types {
		if _, err = fixture.configuration.SetTaskTypeArchived(ctx, "owner", value.ID, value.Version, true); err != nil {
			t.Fatal(err)
		}
	}

	before := fixture.counts(t, ctx)

	// The samples can still be added later. They adapt to the renamed status.
	again, err := fixture.service.Install(ctx, "owner", starter.Options{SampleData: true})
	if err != nil || again.ListID != installed.ListID || again.SampleItems != 5 {
		t.Fatalf("second installation = %+v, %v", again, err)
	}

	stored, err := fixture.organization.GetList(ctx, "owner", list.ID)
	if err != nil || stored.Name != "Mine" || stored.Version != list.Version || len(stored.Commands) != 0 {
		t.Fatalf("list = %+v, %v", stored, err)
	}

	if status := fixture.items(t, ctx, list.ID)["Pack the bags"].Status; status != "Someday" {
		t.Errorf("sample status = %q", status)
	}

	before["organization_items"] += 5
	for name, count := range fixture.counts(t, ctx) {
		if count != before[name] {
			t.Errorf("%s: %d documents, want %d", name, count, before[name])
		}
	}

	// An archived space stays archived, and no other one replaces it.
	space, err := fixture.organization.GetSpace(ctx, "owner", installed.SpaceID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = fixture.organization.ArchiveSpace(ctx, "owner", space.ID, space.Version, false); err != nil {
		t.Fatal(err)
	}

	if _, err = fixture.service.Install(ctx, "owner", starter.Options{SampleData: true}); err != nil {
		t.Fatal(err)
	}

	if count := fixture.counts(t, ctx)["organization_spaces"]; count != 1 {
		t.Errorf("%d spaces after archiving the installed one", count)
	}
}

func TestMongoStarterContentLeavesAnExistingWorkspaceAlone(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	if _, err := fixture.organization.CreateSpace(ctx, "owner", productivity.Space{Name: "Mine"}); err != nil {
		t.Fatal(err)
	}

	before := fixture.counts(t, ctx)

	result, err := fixture.service.Install(ctx, "owner", starter.Options{SampleData: true})
	if err != nil || result != (starter.Result{}) {
		t.Fatalf("result = %+v, %v", result, err)
	}

	for name, count := range fixture.counts(t, ctx) {
		if count != before[name] {
			t.Errorf("%s: %d documents, want %d", name, count, before[name])
		}
	}
}

func TestMongoStarterFailureLeavesNothingBehind(t *testing.T) {
	fixture, ctx := newStarterFixture(t)
	failure := errors.New("interrupted")

	err := fixture.repository.Update(ctx, "owner", func(
		ctx context.Context, state starter.State,
	) (starter.State, error) {
		space, createErr := fixture.organization.CreateSpace(ctx, "owner", productivity.Space{Name: "Half"})
		if createErr != nil {
			return state, createErr
		}

		state.SpaceID = space.ID

		return state, failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}

	state, err := fixture.repository.Get(ctx, "owner")
	if err != nil || state.SpaceID != "" || fixture.counts(t, ctx)["organization_spaces"] != 0 {
		t.Fatalf("state = %+v, counts = %v, %v", state, fixture.counts(t, ctx), err)
	}

	if result, installErr := fixture.service.Install(ctx, "owner", starter.Options{}); installErr != nil ||
		result.SpaceID == "" {
		t.Fatalf("the next attempt = %+v, %v", result, installErr)
	}
}

func TestMongoSampleRemovalKeepsWhatTheUserTouched(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	installed, err := fixture.service.Install(ctx, "owner", starter.Options{SampleData: true})
	if err != nil {
		t.Fatal(err)
	}

	items := fixture.items(t, ctx, installed.ListID)

	edited := items["Pack the bags"]
	edited.Title = "Pack my bags"

	if _, err = fixture.organization.UpdateItem(ctx, edited); err != nil {
		t.Fatal(err)
	}

	if _, err = fixture.organization.CreateItemComment(
		ctx, "owner", items["Renew the library card"].ID, "Do not forget",
	); err != nil {
		t.Fatal(err)
	}

	mine, err := fixture.organization.CreateItem(
		ctx, "owner", installed.ListID, productivity.Item{Type: "Task", Title: "Mine"},
	)
	if err != nil {
		t.Fatal(err)
	}

	removals := make([]starter.Removal, 2)
	errs := make([]error, 2)

	var wg sync.WaitGroup
	for i := range removals {
		wg.Go(func() { removals[i], errs[i] = fixture.service.RemoveSampleData(ctx, "owner") })
	}

	wg.Wait()

	// The project stays with its edited task: two untouched tasks go.
	if err = errors.Join(errs...); err != nil ||
		!slices.Contains(
			removals,
			starter.Removal{Removed: 2, Kept: 3},
		) || !slices.Contains(removals, starter.Removal{}) {
		t.Fatalf("removals = %+v, %v", removals, err)
	}

	items = fixture.items(t, ctx, installed.ListID)
	for title, archived := range map[string]bool{
		"Choose the destination": true, "Book the train tickets": true, "Plan a weekend trip": false,
		"Pack my bags": false, "Renew the library card": false, mine.Title: false,
	} {
		if item, ok := items[title]; !ok || item.IsArchived() != archived {
			t.Errorf("%s: archived = %t, found = %t", title, item.IsArchived(), ok)
		}
	}

	// A late retry of the installation does not bring the samples back.
	if again, installErr := fixture.service.Install(
		ctx,
		"owner",
		starter.Options{SampleData: true},
	); installErr != nil ||
		again.SampleItems != 0 ||
		len(fixture.items(t, ctx, installed.ListID)) != 6 {
		t.Fatalf("installation after the removal = %+v, %v", again, installErr)
	}
}

func TestMongoItemAdditionsAreSeen(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	for collection, document := range map[string]bson.M{
		"organization_item_comments": {"id": "1", "owner_id": "owner", "item_id": "comment"},
		"organization_item_links":    {"id": "1", "owner_id": "owner", "item_id": "other", "target_item_id": "link"},
		"github_issue_links":         {"id": "1", "owner_id": "owner", "item_id": "issue"},
		"attachments":                {"id": "1", "item_id": "attachment", "archived_at": time.Now().UTC()},
		"recurrence_rules":           {"id": "1", "ownerid": "owner", "itemid": "recurrence"},
	} {
		if _, err := fixture.db.DB.Collection(collection).InsertOne(ctx, document); err != nil {
			t.Fatal(err)
		}
	}

	for item, want := range map[string]bool{
		"comment": true, "link": true, "issue": true, "attachment": true, "recurrence": true, "untouched": false,
	} {
		if got, err := fixture.repository.ItemHasAdditions(ctx, "owner", item); err != nil || got != want {
			t.Errorf("%s: additions = %t, %v", item, got, err)
		}
	}
}

func TestMongoListDefaultsAreInstalledOnceByConcurrentCalls(t *testing.T) {
	fixture, ctx := newStarterFixture(t)

	list, err := fixture.organization.CreateList(ctx, "owner", productivity.OrganizationList{Name: "Mine"})
	if err != nil {
		t.Fatal(err)
	}

	errs := make([]error, 4)

	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = fixture.service.InstallListDefaults(ctx, "owner", list.SpaceID, list.ID)
		})
	}

	wg.Wait()

	counts := fixture.counts(t, ctx)
	if err = errors.Join(errs...); err != nil || counts["organization_task_types"] != 1 ||
		counts["organization_item_templates"] != 1 || counts["saved_views"] != 3 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}
