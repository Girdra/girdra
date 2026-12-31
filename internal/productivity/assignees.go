package productivity

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

// OwnerAssignee is the assignee ID of the household owner, who has no member
// document.
const OwnerAssignee = "owner"

const maxItemAssignees = 20

// ItemAssignees checks the members assigned to an item and tells them.
type ItemAssignees interface {
	// CheckAssignees refuses members that do not exist or cannot see the item.
	CheckAssignees(ctx context.Context, item Item, added []string) error
	// AssigneesAdded tells the newly assigned members; it never fails the change.
	AssigneesAdded(ctx context.Context, item Item, added []string)
}

// WithAssignees checks and announces the members assigned to items. Without
// it, any assignee ID is stored as is and nobody is told.
func (s *OrganizationService) WithAssignees(assignees ItemAssignees) *OrganizationService {
	s.assignees = assignees

	return s
}

func validateAssignees(assignees []string) error {
	if len(assignees) > maxItemAssignees {
		return fmt.Errorf("%w: %d personnes assignées au plus", domain.ErrInvalid, maxItemAssignees)
	}

	seen := map[string]bool{}

	for _, id := range assignees {
		if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) || len(id) > maxCustomFieldRefLen || seen[id] {
			return fmt.Errorf("%w: personne assignée invalide", domain.ErrInvalid)
		}

		seen[id] = true
	}

	return nil
}

// AddedAssignees are the assignees of after that before did not have.
func AddedAssignees(before, after []string) []string {
	added := []string{}

	for _, id := range after {
		if !slices.Contains(before, id) {
			added = append(added, id)
		}
	}

	return added
}

func (s *OrganizationService) checkAssignees(ctx context.Context, item Item, before []string) error {
	added := AddedAssignees(before, item.Assignees)
	if s.assignees == nil || len(added) == 0 {
		return nil
	}

	return s.assignees.CheckAssignees(ctx, item, added)
}

func (s *OrganizationService) announceAssignees(ctx context.Context, item Item, before []string) {
	added := AddedAssignees(before, item.Assignees)
	if s.assignees == nil || len(added) == 0 {
		return
	}

	s.assignees.AssigneesAdded(ctx, item, added)
}
