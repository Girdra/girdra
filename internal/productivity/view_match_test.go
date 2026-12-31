package productivity

import (
	"slices"
	"testing"
	"time"
)

func matchedIDs(config ViewConfiguration, items []Item, closed []string, now time.Time) []string {
	ids := []string{}
	for _, item := range MatchView(config, items, closed, now, "camille") {
		ids = append(ids, item.ID)
	}

	return ids
}

func ptr[T any](value T) *T { return &value }

func TestMatchViewFollowsTheFiltersOfTheWebClient(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	items := []Item{
		{
			ID: "a", Title: "Acheter du pain", Status: "En cours", Type: "task",
			DueAt: ptr(time.Date(2026, 12, 2, 23, 30, 0, 0, time.UTC)),
			Fields: map[string]CustomValue{
				"price": {Type: FieldAmount, Amount: ptr(int64(1250))},
				"tags":  {Type: FieldTags, Options: []string{"Maison"}},
			},
		},
		{
			ID: "b", Title: "Peindre", Status: "Clôturé", Type: "task", IsParent: true,
			CompletedAt: ptr(now.Add(-48 * time.Hour)),
			Fields:      map[string]CustomValue{"done": {Type: FieldCheckbox, Checkbox: ptr(true)}},
		},
		{ID: "c", Title: "Sous-tâche", Status: "Non commencé", ParentID: "b", Depth: 1, ParentType: "task"},
		{ID: "d", Title: "Petite sous-tâche", ParentID: "c", Depth: 2, Assignees: []string{"camille", "owner"}},
	}

	cases := []struct {
		name   string
		config ViewConfiguration
		closed []string
		want   []string
	}{
		{"no filter keeps all", ViewConfiguration{}, nil, []string{"a", "b", "c", "d"}},
		{
			"title contains, case-insensitive",
			ViewConfiguration{Filters: []ViewFilter{{Field: "title", Operator: "contains", Values: []string{"PAIN"}}}},
			nil,
			[]string{"a"},
		},
		{
			"incomplete filters are ignored",
			ViewConfiguration{Filters: []ViewFilter{{Field: "title", Operator: "contains", Values: []string{" "}}}},
			nil,
			[]string{"a", "b", "c", "d"},
		},
		{
			"status in",
			ViewConfiguration{
				Filters: []ViewFilter{{Field: "status", Operator: "in", Values: []string{"En cours", "Clôturé"}}},
			},
			nil,
			[]string{"a", "b"},
		},
		{
			"due date on the UTC day",
			ViewConfiguration{Filters: []ViewFilter{{Field: "dueAt", Operator: "on", Values: []string{"2026-12-02"}}}},
			nil,
			[]string{"a"},
		},
		{
			"due date empty",
			ViewConfiguration{Filters: []ViewFilter{{Field: "dueAt", Operator: "empty"}}},
			nil,
			[]string{"b", "c", "d"},
		},
		{
			"completed within days",
			ViewConfiguration{
				Filters: []ViewFilter{{Field: "completedAt", Operator: "newer-than-days", Values: []string{"3"}}},
			},
			nil,
			[]string{"b"},
		},
		{
			"completed long ago",
			ViewConfiguration{
				Filters: []ViewFilter{{Field: "completedAt", Operator: "older-than-days", Values: []string{"3"}}},
			},
			nil,
			[]string{},
		},
		{
			"roots only",
			ViewConfiguration{Filters: []ViewFilter{{Field: "hasParent", Operator: "eq", Values: []string{"false"}}}},
			nil,
			[]string{"a", "b"},
		},
		{
			"descendants of an item",
			ViewConfiguration{Filters: []ViewFilter{{Field: "descendants", Operator: "eq", Values: []string{"b"}}}},
			nil,
			[]string{"c", "d"},
		},
		{
			"depth",
			ViewConfiguration{Filters: []ViewFilter{{Field: "depth", Operator: "eq", Values: []string{"2"}}}},
			nil,
			[]string{"d"},
		},
		{
			"amount in cents",
			ViewConfiguration{Filters: []ViewFilter{{Field: "field:price", Operator: "eq", Values: []string{"12,5"}}}},
			nil,
			[]string{"a"},
		},
		{
			"unchecked box matches « Non »",
			ViewConfiguration{Filters: []ViewFilter{{Field: "field:done", Operator: "eq", Values: []string{"false"}}}},
			nil,
			[]string{"a", "c", "d"},
		},
		{
			"tags contain",
			ViewConfiguration{
				Filters: []ViewFilter{{Field: "field:tags", Operator: "contains", Values: []string{"mais"}}},
			},
			nil,
			[]string{"a"},
		},
		{
			"or logic",
			ViewConfiguration{
				FilterLogic: FilterLogicOr,
				Filters: []ViewFilter{
					{Field: "title", Operator: "contains", Values: []string{"pain"}},
					{Field: "depth", Operator: "eq", Values: []string{"2"}},
				},
			},
			nil,
			[]string{"a", "d"},
		},
		{
			"hide closed by status group, or completion without status",
			ViewConfiguration{HideClosed: true},
			[]string{"Clôturé"},
			[]string{"a", "c", "d"},
		},
		{
			"assigned to me",
			ViewConfiguration{Filters: []ViewFilter{{Field: "assignees", Operator: "in", Values: []string{"me"}}}},
			nil,
			[]string{"d"},
		},
		{
			"assigned to nobody",
			ViewConfiguration{Filters: []ViewFilter{{Field: "assignees", Operator: "empty"}}},
			nil,
			[]string{"a", "b", "c"},
		},
		{
			"nested groups",
			ViewConfiguration{FilterExpression: &ViewFilterExpression{
				Logic:  FilterLogicAnd,
				Groups: []ViewFilterGroup{{ID: "g1", Logic: FilterLogicOr, Order: 1}},
				Filters: []ViewFilterExpressionFilter{
					{Order: 0, Field: "hasParent", Operator: "eq", Values: []string{"true"}},
					{ParentID: "g1", Order: 0, Field: "title", Operator: "contains", Values: []string{"petite"}},
					{ParentID: "g1", Order: 1, Field: "status", Operator: "in", Values: []string{"Non commencé"}},
				},
			}},
			nil,
			[]string{"c", "d"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := matchedIDs(tc.config, items, tc.closed, now)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClosedStatusesComeFromDoneAndClosedGroups(t *testing.T) {
	list := OrganizationList{Statuses: []ListStatus{
		{
			Name:  "À faire",
			Group: StatusActive,
		},
		{Name: "Fait", Group: StatusDone},
		{Name: "Abandonné", Group: StatusClosed},
	}}

	if got := list.ClosedStatuses(); !slices.Equal(got, []string{"Fait", "Abandonné"}) {
		t.Fatalf("closed statuses = %v", got)
	}
}
