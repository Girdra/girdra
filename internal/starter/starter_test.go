package starter

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

func TestInstalledStatusesEndWithOneClosingColumn(t *testing.T) {
	for name, test := range map[string]struct{ names, want []string }{
		"no status":              {nil, []string{"Not started:active", "In progress:active", "Closed:closed"}},
		"built-in names":         {defaultStatusNames(), []string{"Not started:active", "In progress:active", "Closed:closed"}},
		"user-supplied statuses": {[]string{"To do", "Done"}, []string{"To do:active", "Done:active", "Closed:closed"}},
		"already closing":        {[]string{"Open", "closed"}, []string{"Open:active", "Closed:closed"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := []string{}
			for _, status := range installedStatuses(test.names) {
				got = append(got, status.Name+":"+string(status.Group))
			}

			if !slices.Equal(got, test.want) {
				t.Fatalf("statuses = %s", strings.Join(got, ", "))
			}
		})
	}
}

func TestSamplesFollowTheVocabularyOfTheList(t *testing.T) {
	now := time.Date(2026, 3, 4, 15, 30, 0, 0, time.UTC)
	priority := productivity.FieldDefinition{ID: "priority", Options: []string{"High", "Low"}}
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "a", Name: "Done", Group: productivity.StatusActive},
		{ID: "b", Name: "Finished", Group: productivity.StatusDone},
	}}

	active := sample{group: productivity.StatusActive, column: 1, priority: priorityHigh, dueIn: 2}.
		item(list, priority, now)
	if active.Status != "Done" || active.CompletedAt != nil || active.Fields["priority"].Option != "Low" ||
		!active.DueAt.Equal(time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("active sample = %+v", active)
	}

	// The list has no closed status and no fourth priority: both stay unset.
	closed := sample{group: productivity.StatusClosed, priority: priorityLow}.item(list, priority, now)
	if closed.Status != "" || closed.CompletedAt != nil || closed.Fields != nil {
		t.Errorf("closed sample = %+v", closed)
	}
}
