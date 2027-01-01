package productivity

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

type assigneesHook struct {
	checked, added [][]string
	refuse         string
}

func (h *assigneesHook) CheckAssignees(_ context.Context, _ Item, added []string) error {
	h.checked = append(h.checked, added)
	if slices.Contains(added, h.refuse) {
		return domain.ErrInvalid
	}

	return nil
}

func (h *assigneesHook) AssigneesAdded(_ context.Context, _ Item, added []string) {
	h.added = append(h.added, added)
}

func TestItemAssigneesAreCheckedKeptAndAnnounced(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{
			"courses": {
				ID:         "courses",
				OwnerID:    "owner",
				Name:       "Courses",
				Domain:     "personal",
				Version:    1,
				Visibility: VisibilityPrivate,
			},
		},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	hook := &assigneesHook{refuse: "lea"}
	service := NewOrganizationService(repo, organizationTestClock{}).WithAssignees(hook)

	item, err := service.CreateItem(context.Background(), "owner", "courses", Item{
		Type: "task", Title: "Pain", Assignees: []string{"camille"},
	})
	if err != nil {
		t.Fatal(err)
	}

	item.Title, item.Assignees = "Pain complet", nil

	item, err = service.UpdateItem(context.Background(), item)
	if err != nil || !slices.Equal(item.Assignees, []string{"camille"}) {
		t.Fatalf("an update without assignees keeps them: %+v, %v", item.Assignees, err)
	}

	item.Assignees = []string{"camille", "owner"}

	item, err = service.UpdateItem(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}

	if len(hook.added) != 2 || !slices.Equal(hook.added[1], []string{"owner"}) {
		t.Fatalf("only new assignees are announced: %v", hook.added)
	}

	item.Assignees = []string{"lea"}
	if _, err = service.UpdateItem(context.Background(), item); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a refused assignee must fail the change: %v", err)
	}

	item.Assignees = []string{"camille", "camille"}
	if _, err = service.UpdateItem(context.Background(), item); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("duplicate assignees must be refused: %v", err)
	}

	item.Assignees = []string{}

	item, err = service.UpdateItem(context.Background(), item)
	if err != nil || len(item.Assignees) != 0 {
		t.Fatalf("an empty list unassigns everybody: %+v, %v", item.Assignees, err)
	}
}
