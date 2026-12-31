package securityaudit

import (
	"context"
	"strings"
	"testing"
	"time"
)

type memoryRepository struct{ events []Event }

func (r *memoryRepository) Create(_ context.Context, event Event) error {
	r.events = append(r.events, event)

	return nil
}

func (r *memoryRepository) List(
	_ context.Context,
	owner string,
	filter Filter,
) ([]Event, error) {
	result := make([]Event, 0)

	for _, event := range r.events {
		if event.OwnerID != owner || (filter.Action != "" && event.Action != filter.Action) {
			continue
		}

		if filter.From != nil && event.CreatedAt.Before(*filter.From) {
			continue
		}

		if filter.To != nil && event.CreatedAt.After(*filter.To) {
			continue
		}

		result = append(result, event)
		if len(result) == filter.Limit {
			break
		}
	}

	return result, nil
}

func TestAuditRecordsOnlyBoundedIdentifiersAndFiltersByOwnerAndAction(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)

	service.now = func() time.Time { return time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC) }
	if err := service.Record(
		context.Background(),
		" Owner@Example.com ",
		"mcp:public-client",
		"mcp.write",
		"girdra_update_list",
		"success",
	); err != nil {
		t.Fatal(err)
	}

	if err := service.Record(
		context.Background(), "other@example.com", "user", "data.delete", "/api/v1/items", "success",
	); err != nil {
		t.Fatal(err)
	}

	events, err := service.List(context.Background(), "owner@example.com", Filter{
		Action: "mcp.write", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 1 || events[0].Actor != "mcp:public-client" ||
		events[0].Resource != "girdra_update_list" || events[0].CreatedAt.Location() != time.UTC {
		t.Fatalf("unexpected filtered events: %+v", events)
	}

	serialized := events[0].ID + events[0].Actor + events[0].Resource + events[0].Action
	for _, secret := range []string{"refresh", "token", "secret", "arguments"} {
		if strings.Contains(strings.ToLower(serialized), secret) {
			t.Fatalf("audit event contains forbidden detail %q: %+v", secret, events[0])
		}
	}
}

func TestAuditFilterRejectsArbitraryActionNamesAndBoundsLimit(t *testing.T) {
	service := NewService(&memoryRepository{})
	if _, err := service.List(context.Background(), "owner@example.com", Filter{
		Action: "owner@example.com?secret=raw",
	}); err == nil {
		t.Fatal("expected invalid action filter to be rejected")
	}

	if _, err := service.List(context.Background(), "owner@example.com", Filter{Limit: 1000}); err != nil {
		t.Fatal(err)
	}
}
