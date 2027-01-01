package productivity

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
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

// ListDefaults are the values an instance gives to its new lists. They are
// copied on the list at creation, so that all the lists of an instance created
// with other defaults keep the same vocabulary. Empty values mean the built-in ones.
type ListDefaults struct {
	Statuses        []ListStatus
	PriorityName    string
	PriorityOptions []string
	ItemPrefix      string
}

// ListDefaultsRepository reads the defaults recorded for the instance, when
// they differ from the built-in ones.
type ListDefaultsRepository interface {
	ListDefaults(ctx context.Context) (ListDefaults, error)
}

// DefaultStatuses are offered by every list that has no statuses of its own.
// Items store the name of their status: changing a name here requires a
// migration that first writes the previous defaults on the existing lists.
func DefaultStatuses() []ListStatus {
	return []ListStatus{
		{ID: defaultStatusIDPrefix + "todo", Name: "Not started", Color: "gray", Group: StatusActive},
		{ID: defaultStatusIDPrefix + "doing", Name: "In progress", Color: "blue", Group: StatusActive},
		{ID: defaultStatusIDPrefix + "done", Name: "Closed", Color: "green", Group: StatusClosed},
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

// StatusGroupOf returns the group of a status of a list. The definition of the
// list decides; the name is read only when the list no longer defines it. A
// status defined without a group (old data) is active.
func StatusGroupOf(statuses []ListStatus, name string) StatusGroup {
	for _, status := range statuses {
		if status.Name == name {
			return status.definedGroup()
		}
	}

	return legacyStatusGroup(name)
}

// IsFinalStatus tells whether a status ends the work: done or closed.
func IsFinalStatus(statuses []ListStatus, name string) bool {
	return StatusGroupOf(statuses, name).IsFinal()
}

// IsFinal tells whether the statuses of the group end the work.
func (g StatusGroup) IsFinal() bool { return g == StatusDone || g == StatusClosed }

// FirstStatusName is the first status of a group in the order of the list, or
// an empty name when the group has none.
func FirstStatusName(statuses []ListStatus, group StatusGroup) string {
	for _, status := range statuses {
		if status.definedGroup() == group {
			return status.Name
		}
	}

	return ""
}

func (s ListStatus) definedGroup() StatusGroup {
	if s.Group == "" {
		return StatusActive
	}

	return s.Group
}

// legacyStatusGroup is the only place that reads the meaning of a status from
// its name. Old items and linked sources may carry a final status that their
// list does not define; the names are those the application wrote before
// statuses had a group. Do not add names or translations: a status defined by a
// list has a group.
func legacyStatusGroup(name string) StatusGroup {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "done", "terminé":
		return StatusDone
	case "fermé", "clôturé":
		return StatusClosed
	default:
		return ""
	}
}

func (s *OrganizationService) listDefaults(ctx context.Context) (ListDefaults, error) {
	defaults := ListDefaults{}

	if repository, ok := s.repository.(ListDefaultsRepository); ok {
		var err error
		if defaults, err = repository.ListDefaults(ctx); err != nil {
			return ListDefaults{}, err
		}
	}

	if defaults.ItemPrefix == "" {
		defaults.ItemPrefix = DefaultItemPrefix
	}

	return defaults, nil
}

// applyListDefaults copies the defaults of the instance on a new list.
func (s *OrganizationService) applyListDefaults(ctx context.Context, list *OrganizationList) error {
	defaults, err := s.listDefaults(ctx)
	if err != nil {
		return err
	}

	if list.ItemPrefix == "" {
		list.ItemPrefix = defaults.ItemPrefix
	}

	if len(list.Statuses) == 0 && list.Capability != ListCapabilityProjected {
		list.Statuses = defaults.Statuses
	}

	// An import brings the priority labels of its source, which its items already use.
	if len(list.PriorityOptions) == 0 {
		list.PriorityName, list.PriorityOptions = defaults.PriorityName, defaults.PriorityOptions
	}

	return nil
}

// validateItemStatus checks the destination workflow using its configured names.
// Business projections carry their source status and are handled by their domain.
func validateItemStatus(list OrganizationList, status string) error {
	for _, candidate := range list.EffectiveStatuses() {
		if candidate.Name == status {
			return nil
		}
	}

	return message.StatusNotInList.As(domain.ErrInvalid, "status", status, "list", list.Name)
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
		return message.StatusesLimit.As(domain.ErrInvalid, "max", maxListStatuses)
	}

	names, ids := map[string]bool{}, map[string]bool{}

	for _, status := range statuses {
		name := strings.TrimSpace(status.Name)
		if name == "" || name != status.Name || len(name) > maxStatusNameLength {
			return message.StatusNameInvalid.As(domain.ErrInvalid, "max", maxStatusNameLength)
		}

		key := strings.ToLower(name)
		if names[key] {
			return message.StatusDuplicate.As(domain.ErrInvalid, "status", name)
		}

		names[key] = true

		if status.ID == "" || ids[status.ID] {
			return fmt.Errorf("%w: missing or duplicate status ID", domain.ErrInvalid)
		}

		ids[status.ID] = true

		if !statusColorPattern.MatchString(status.Color) {
			return message.ColorInvalid.As(domain.ErrInvalid)
		}

		switch status.Group {
		case StatusActive, StatusDone, StatusClosed:
		default:
			return message.StatusGroupInvalid.As(domain.ErrInvalid)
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
