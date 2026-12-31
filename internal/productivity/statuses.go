package productivity

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

// StatusGroup tells what a status means for the work: still going, done but kept
// open, or closed. The Board orders columns by the list order, the group only
// drives meaning (a done item is not late).
type StatusGroup string

const (
	StatusActive StatusGroup = "active"
	StatusDone   StatusGroup = "done"
	StatusClosed StatusGroup = "closed"

	maxListStatuses       = 20
	maxStatusNameLength   = 40
	itemOrderStep         = 1024
	systemListIDPrefix    = "system:"
	defaultStatusIDPrefix = "default:"
)

var statusColorPattern = regexp.MustCompile(`^(#[0-9a-fA-F]{6}|[a-z-]{1,20})?$`)

// ListStatus is one workflow column. Items refer to a status by its name.
type ListStatus struct {
	ID    string      `json:"id,omitempty"`
	Name  string      `json:"name"`
	Color string      `json:"color,omitempty"`
	Group StatusGroup `json:"group,omitempty"`
}

// StatusSet is a named, reusable workflow for a list.
type StatusSet struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Statuses []ListStatus `json:"statuses"`
}

// DefaultStatuses are offered by every list that has no statuses of its own.
func DefaultStatuses() []ListStatus {
	return []ListStatus{
		{ID: defaultStatusIDPrefix + "todo", Name: "Non commencé", Color: "gray", Group: StatusActive},
		{ID: defaultStatusIDPrefix + "doing", Name: "En cours", Color: "blue", Group: StatusActive},
		{ID: defaultStatusIDPrefix + "done", Name: "Clôturé", Color: "green", Group: StatusClosed},
	}
}

// EffectiveStatuses are the statuses clients should show. Projected lists mirror
// business aggregates; their items carry the source status instead.
func (l OrganizationList) EffectiveStatuses() []ListStatus {
	if l.Capability == ListCapabilityProjected {
		return []ListStatus{}
	}

	if len(l.Statuses) > 0 {
		return l.Statuses
	}

	return DefaultStatuses()
}

// validateItemStatus checks the destination workflow using its configured names.
// Business projections carry their source status and are handled by their domain.
func validateItemStatus(list OrganizationList, status string) error {
	for _, candidate := range list.EffectiveStatuses() {
		if candidate.Name == status {
			return nil
		}
	}

	return fmt.Errorf("%w: statut « %s » absent de la liste « %s »", domain.ErrInvalid, status, list.Name)
}

// Keep legacy values on ordinary edits, but validate every status change or move.
func validateItemStatusChange(current Item, next *Item, list OrganizationList) error {
	if next.Status == "" && next.ListID == current.ListID {
		next.Status = current.Status
	}

	if next.ListID != current.ListID || (current.Resource == nil && next.Status != current.Status) {
		return validateItemStatus(list, next.Status)
	}

	return nil
}

func validateListStatuses(statuses []ListStatus) error {
	if len(statuses) > maxListStatuses {
		return fmt.Errorf("%w: %d statuts au plus par liste", domain.ErrInvalid, maxListStatuses)
	}

	names, ids := map[string]bool{}, map[string]bool{}

	for _, status := range statuses {
		name := strings.TrimSpace(status.Name)
		if name == "" || name != status.Name || len(name) > maxStatusNameLength {
			return fmt.Errorf(
				"%w: nom de statut invalide (%d caractères au plus)",
				domain.ErrInvalid,
				maxStatusNameLength,
			)
		}

		key := strings.ToLower(name)
		if names[key] {
			return fmt.Errorf("%w: le statut « %s » existe déjà", domain.ErrInvalid, name)
		}

		names[key] = true

		if status.ID == "" || ids[status.ID] {
			return fmt.Errorf("%w: identifiant de statut manquant ou dupliqué", domain.ErrInvalid)
		}

		ids[status.ID] = true

		if !statusColorPattern.MatchString(status.Color) {
			return fmt.Errorf("%w: couleur de statut invalide", domain.ErrInvalid)
		}

		switch status.Group {
		case StatusActive, StatusDone, StatusClosed:
		default:
			return fmt.Errorf("%w: groupe de statut invalide", domain.ErrInvalid)
		}
	}

	return nil
}

// normalizeStatuses trims names and gives a stable identity to new statuses.
func normalizeStatuses(statuses []ListStatus) []ListStatus {
	out := make([]ListStatus, len(statuses))
	for i, status := range statuses {
		status.Name = strings.TrimSpace(status.Name)
		if status.ID == "" {
			status.ID = uuid.NewV7().String()
		}

		if status.Group == "" {
			status.Group = StatusActive
		}

		out[i] = status
	}

	return out
}

// renamedStatuses maps the old name to the new one for statuses kept by identity.
func renamedStatuses(before, after []ListStatus) map[string]string {
	byID := make(map[string]string, len(before))
	for _, status := range before {
		byID[status.ID] = status.Name
	}

	renamed := map[string]string{}

	for _, status := range after {
		if old, ok := byID[status.ID]; ok && old != status.Name {
			renamed[old] = status.Name
		}
	}

	return renamed
}

// renameItemStatuses follows a renamed status so that no item is left on a name
// that no longer exists. Archived items are updated too: they can be restored.
func (s *OrganizationService) renameItemStatuses(
	ctx context.Context,
	owner, listID string,
	renamed map[string]string,
) error {
	if len(renamed) == 0 {
		return nil
	}

	items, err := s.repository.ListItems(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return err
	}

	for _, item := range items {
		name, ok := renamed[item.Status]
		if !ok {
			continue
		}

		item.Status = name
		item.Version++
		item.UpdatedAt = s.clock.Now().UTC()

		if err = s.repository.UpdateItem(ctx, item); err != nil {
			return err
		}
	}

	return nil
}

// nextItemOrder places a new item after the last one, leaving room to insert
// between neighbours without renumbering.
func (s *OrganizationService) nextItemOrder(ctx context.Context, owner, listID string) (int, error) {
	items, err := s.repository.ListItems(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return 0, err
	}

	highest := 0

	for _, item := range items {
		highest = max(highest, item.Order)
	}

	return highest + itemOrderStep, nil
}
