package mongo

import (
	"testing"
	"time"
)

func TestOrganizationItemOperation(t *testing.T) {
	archivedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name     string
		previous *time.Time
		next     *time.Time
		want     string
	}{
		{name: "content update", previous: nil, next: nil, want: "updated"},
		{name: "archive", previous: nil, next: &archivedAt, want: "archived"},
		{name: "restore", previous: &archivedAt, next: nil, want: "restored"},
		{name: "edit archived item", previous: &archivedAt, next: &archivedAt, want: "updated"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := organizationItemOperation(test.previous, test.next); got != test.want {
				t.Fatalf("organizationItemOperation() = %q, want %q", got, test.want)
			}
		})
	}
}
