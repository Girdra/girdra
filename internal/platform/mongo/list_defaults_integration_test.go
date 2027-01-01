package mongo

// French labels here represent values from an existing instance and must remain readable after migration.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	platformmigrations "go.girdra.dev/girdra/internal/platform/migrations"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func statusNames(statuses []productivity.ListStatus) []string {
	names := []string{}
	for _, status := range statuses {
		names = append(names, status.Name)
	}

	return names
}

func priorityOptions(
	t *testing.T, ctx context.Context, service *productivity.OrganizationService, listID string,
) []string {
	t.Helper()

	field, err := service.GetField(ctx, "owner", productivity.StandardPriorityFieldID(listID))
	if err != nil {
		t.Fatal(err)
	}

	return field.Options
}

func TestMongoMigrationKeepsTheDefaultsOfAnExistingInstance(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	previousStatuses := []string{"Non commencé", "En cours", "Clôturé"}
	previousPriorities := []string{"Urgente", "Haute", "Normale", "Basse"}

	if err := newMongoMigrationStore(db).Ensure(ctx, platformmigrations.Baseline); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	list := func(id string, extra bson.M) bson.M {
		document := bson.M{
			"id": id, "owner_id": "owner", "name": id, "domain": "follow_up_list", "visibility": "private",
			"capability": "managed", "space_id": "space", "version": int64(4), "created_at": now, "updated_at": now,
		}
		for key, value := range extra {
			document[key] = value
		}

		return document
	}

	if _, err := db.DB.Collection("organization_lists").InsertMany(ctx, []any{
		list("missing", bson.M{"pull_request_closing_status_id": "default:done"}),
		list("empty", bson.M{"statuses": bson.A{}, "archived_at": now}),
		list("custom", bson.M{"statuses": bson.A{bson.M{"id": "a", "name": "Terminé", "group": "active"}}}),
		list("projected", bson.M{"capability": "projected"}),
	}); err != nil {
		t.Fatal(err)
	}

	// The second start runs the migration again, as after an interrupted attempt.
	for attempt := range 2 {
		if _, err := db.DB.Collection(migrationCollectionName).UpdateOne(
			ctx, bson.M{"_id": migrationDocumentID}, bson.M{"$set": bson.M{"version": platformmigrations.Baseline}},
		); err != nil {
			t.Fatal(err)
		}

		if err := startOn(t, ctx, db); err != nil {
			t.Fatalf("start %d: %v", attempt, err)
		}
	}

	repository := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repository, domain.UTCClock{})

	for id, want := range map[string][]string{
		"missing": previousStatuses, "empty": previousStatuses, "custom": {"Terminé"}, "projected": {},
	} {
		stored, err := repository.GetOrganizationList(ctx, "owner", id)
		if err != nil {
			t.Fatal(err)
		}

		if got := statusNames(stored.EffectiveStatuses()); !slices.Equal(got, want) {
			t.Errorf("%s: statuses = %v, want %v", id, got, want)
		}

		if stored.Version != 4 || !stored.UpdatedAt.Equal(now) {
			t.Errorf("%s: version %d, updated at %s", id, stored.Version, stored.UpdatedAt)
		}

		if got := priorityOptions(t, ctx, service, id); !slices.Equal(got, previousPriorities) {
			t.Errorf("%s: priorities = %v", id, got)
		}

		if id == "missing" && stored.Validate() != nil {
			t.Errorf("the closing status is lost: %v", stored.Validate())
		}
	}

	created, err := service.CreateList(ctx, "owner", productivity.OrganizationList{Name: "Next"})
	if err != nil {
		t.Fatal(err)
	}

	stored, err := repository.GetOrganizationList(ctx, "owner", created.ID)
	if err != nil || !slices.Equal(statusNames(stored.Statuses), previousStatuses) ||
		!slices.Equal(priorityOptions(t, ctx, service, created.ID), previousPriorities) {
		t.Fatalf("a new list left the vocabulary of its instance: %+v, %v", stored, err)
	}

	// An item keeps its status and priority through an ordinary edit.
	item, err := service.CreateItem(ctx, "owner", "custom", productivity.Item{
		Type: "task", Title: "A", Fields: map[string]productivity.CustomValue{
			productivity.StandardPriorityFieldID("custom"): {Type: productivity.FieldSelect, Option: "Haute"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	item.Title = "B"
	if item, err = service.UpdateItem(ctx, item); err != nil || item.Status != "Terminé" {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestMongoNewInstanceUsesEnglishDefaults(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	// A schema 42 database without any list holds no previous name either.
	if err := errors.Join(startOn(t, ctx, db), db.keepListDefaults(ctx)); err != nil {
		t.Fatal(err)
	}

	service := productivity.NewOrganizationService(NewProductivityRepository(db), domain.UTCClock{})

	list, err := service.CreateList(ctx, "owner", productivity.OrganizationList{Name: "First"})
	if err != nil {
		t.Fatal(err)
	}

	if got := statusNames(
		list.EffectiveStatuses(),
	); !slices.Equal(
		got,
		[]string{"Not started", "In progress", "Closed"},
	) {
		t.Errorf("statuses = %v", got)
	}

	if got := priorityOptions(
		t,
		ctx,
		service,
		list.ID,
	); !slices.Equal(
		got,
		[]string{"Urgent", "High", "Normal", "Low"},
	) {
		t.Errorf("priorities = %v", got)
	}
}

func TestMongoNewInstanceNumbersItemsWithTheNeutralPrefix(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	// A schema 44 database that was never used has no previous number either.
	if err := errors.Join(startOn(t, ctx, db), db.keepItemPrefix(ctx)); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repository, domain.UTCClock{})

	list, err := service.CreateList(ctx, "owner", productivity.OrganizationList{Name: "First"})
	if err != nil || list.ItemPrefix != "TASK" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	create := func(prefix string) (string, error) {
		item, createErr := service.CreateItem(
			ctx, "owner", list.ID, productivity.Item{Type: "Task", Title: "A", ItemPrefix: prefix},
		)

		return item.PublicID, createErr
	}

	if id, createErr := create(""); createErr != nil || id != "TASK-1" {
		t.Fatalf("first item = %q, %v", id, createErr)
	}

	if _, createErr := create("HS"); !errors.Is(createErr, domain.ErrInvalid) {
		t.Fatalf("the former prefix is still implicit: %v", createErr)
	}

	// The former prefix is an ordinary one here: it must be created first.
	if err = service.CreateItemPrefix(ctx, "owner", "HS"); err != nil {
		t.Fatal(err)
	}

	if id, createErr := create("HS"); createErr != nil || id != "HS-1" {
		t.Fatalf("item with the former prefix = %q, %v", id, createErr)
	}

	if prefixes, listErr := service.ListItemPrefixes(ctx, "owner"); listErr != nil ||
		!slices.Equal(prefixes, []string{"TASK", "HS"}) {
		t.Fatalf("prefixes = %v, %v", prefixes, listErr)
	}

	for _, query := range []string{"TASK-1", "task1"} {
		results, searchErr := repository.SearchItems(ctx, "owner", query, "", "", "", false)
		if searchErr != nil || len(results) == 0 || results[0].Item.PublicID != "TASK-1" {
			t.Errorf("search %q = %+v, %v", query, results, searchErr)
		}
	}
}

func TestMongoMigrationKeepsTheImplicitPrefixOfAnExistingInstance(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := newMongoMigrationStore(db).Ensure(ctx, 44); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	list := func(id string, extra bson.M) bson.M {
		document := bson.M{
			"id": id, "owner_id": "owner", "name": id, "domain": "follow_up_list", "visibility": "private",
			"capability": "managed", "space_id": "space", "version": int64(4), "created_at": now, "updated_at": now,
		}
		for key, value := range extra {
			document[key] = value
		}

		return document
	}

	if _, err := db.DB.Collection("organization_lists").InsertMany(ctx, []any{
		list(
			"implicit",
			nil,
		),
		list("explicit", bson.M{"item_prefix": "HS"}),
		list("custom", bson.M{"item_prefix": "JWT"}),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := db.DB.Collection(organizationItemPublicIDSequenceCollection).InsertMany(ctx, []any{
		bson.M{"_id": "owner", "last": int64(41)},
		bson.M{"_id": "prefix:owner:JWT", "owner_id": "owner", "prefix": "JWT", "last": int64(7)},
	}); err != nil {
		t.Fatal(err)
	}

	// The second run follows an interrupted attempt.
	if err := errors.Join(startOn(t, ctx, db), db.keepItemPrefix(ctx)); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repository, domain.UTCClock{})

	for _, step := range []struct{ list, want string }{
		{"implicit", "HS-42"}, {"explicit", "HS-43"}, {"custom", "JWT-8"},
	} {
		stored, err := repository.GetOrganizationList(ctx, "owner", step.list)
		if err != nil || stored.Version != 4 || !stored.UpdatedAt.Equal(now) || stored.PriorityName != "Priorité" {
			t.Fatalf("list %s = %+v, %v", step.list, stored, err)
		}

		item, err := service.CreateItem(ctx, "owner", step.list, productivity.Item{Type: "task", Title: "A"})
		if err != nil || item.PublicID != step.want {
			t.Fatalf("item in %s = %q, %v; want %s", step.list, item.PublicID, err, step.want)
		}
	}

	created, err := service.CreateList(ctx, "owner", productivity.OrganizationList{Name: "Next"})
	if err != nil || created.ItemPrefix != "HS" || created.PriorityName != "Priorité" {
		t.Fatalf("new list = %+v, %v", created, err)
	}

	if prefixes, listErr := service.ListItemPrefixes(ctx, "owner"); listErr != nil ||
		!slices.Equal(prefixes, []string{"HS", "JWT"}) {
		t.Fatalf("prefixes = %v, %v", prefixes, listErr)
	}
}
