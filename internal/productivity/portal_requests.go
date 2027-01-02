package productivity

import (
	"context"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// PortalPendingStatusID is the status of the requests that wait for moderation.
// Items store the name of their status, so the status is recognised by this
// identifier: its label can be renamed, its identifier never changes.
const PortalPendingStatusID = "portal:pending"

const (
	portalPendingStatusName = "Pending moderation"
	// CommunityTag records that an item comes from the public portal.
	CommunityTag = "community"
	// PortalRequestProvenance marks the items that a visitor asked for.
	PortalRequestProvenance = "portal:request"
)

// PortalIntakeGuard tells whether a list accepts requests from the portal. It
// keeps the pending status in place while it does.
type PortalIntakeGuard interface {
	PortalIntakeEnabled(ctx context.Context, owner, listID string) bool
}

// SetPortalIntakeGuard installs the guard of the pending status.
func (s *OrganizationService) SetPortalIntakeGuard(guard PortalIntakeGuard) { s.intakeGuard = guard }

type moderationKey struct{}

// PendingStatusName returns the label of the pending status of a list.
func (l OrganizationList) PendingStatusName() (string, bool) {
	for _, status := range l.Statuses {
		if status.ID == PortalPendingStatusID {
			return status.Name, true
		}
	}

	return "", false
}

// IsPending tells whether an item of the list waits for moderation.
func (l OrganizationList) IsPending(item Item) bool {
	name, ok := l.PendingStatusName()

	return ok && item.Status == name
}

func withoutPending(list OrganizationList, items []Item) []Item {
	name, ok := list.PendingStatusName()
	if !ok {
		return items
	}

	return slices.DeleteFunc(items, func(item Item) bool { return item.Status == name })
}

// EnsurePortalPendingStatus adds the pending status to a list that has none,
// and returns the list. A list that already has one is left as it is.
func (s *OrganizationService) EnsurePortalPendingStatus(
	ctx context.Context,
	owner, listID string,
) (OrganizationList, error) {
	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return OrganizationList{}, err
	}

	if list.IsArchived() {
		return OrganizationList{}, domain.ErrArchived
	}

	if list.Capability == ListCapabilityProjected {
		return OrganizationList{}, message.ListReadOnly.As(domain.ErrInvalid)
	}

	if _, ok := list.PendingStatusName(); ok {
		return list, nil
	}

	name := portalPendingStatusName

	for taken := func(n string) bool {
		return slices.ContainsFunc(list.EffectiveStatuses(), func(st ListStatus) bool { return st.Name == n })
	}; taken(name); {
		name += " (portal)"
	}

	statuses := slices.Clone(list.EffectiveStatuses())
	statuses = append(statuses, ListStatus{ID: PortalPendingStatusID, Name: name, Color: "gray", Group: StatusActive})
	list.Statuses = statuses

	return s.UpdateList(ctx, list)
}

// CreatePortalRequest stores a request of a visitor as an item of the backlog.
// Whatever the caller sends, the item starts in the pending status: it leaves
// it only through ModeratePortalRequest.
func (s *OrganizationService) CreatePortalRequest(
	ctx context.Context,
	owner, listID string,
	item Item,
) (Item, error) {
	list, err := s.EnsurePortalPendingStatus(ctx, owner, listID)
	if err != nil {
		return Item{}, err
	}

	name, _ := list.PendingStatusName()
	item.Status = name
	item.Provenance = PortalRequestProvenance
	item.ParentID, item.Assignees, item.Resource = "", nil, nil
	item.Fields, item.Checklists = nil, nil
	item.DueAt, item.CompletedAt = nil, nil

	return s.createItem(ctx, owner, listID, item, false)
}

// ModeratePortalRequest moves a pending request to another status, and marks
// it as coming from the community. It is the only way out of the pending status.
func (s *OrganizationService) ModeratePortalRequest(
	ctx context.Context,
	owner, itemID, status string,
) (Item, error) {
	item, err := s.repository.GetItem(ctx, owner, itemID)
	if err != nil {
		return Item{}, err
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, item.ListID)
	if err != nil {
		return Item{}, err
	}

	if !list.IsPending(item) {
		return Item{}, message.PortalRequestNotPending.As(domain.ErrInvalid)
	}

	if pending, _ := list.PendingStatusName(); status == pending {
		return Item{}, message.PortalRequestNotPending.As(domain.ErrInvalid)
	}

	if item, err = s.withCommunityTag(ctx, list, item); err != nil {
		return Item{}, err
	}

	item.Status = status

	return s.UpdateItem(context.WithValue(ctx, moderationKey{}, true), item)
}

func (s *OrganizationService) withCommunityTag(ctx context.Context, list OrganizationList, item Item) (Item, error) {
	if !slices.Contains(list.TagOptions, CommunityTag) {
		list.TagOptions = append(slices.Clone(list.TagOptions), CommunityTag)
		list.Version++
		list.UpdatedAt = s.clock.Now().UTC()

		if err := s.repository.UpdateOrganizationList(ctx, list); err != nil {
			return Item{}, err
		}
	}

	key := standardTagsFieldID(list.ID)

	tags := item.Fields[key]
	if !slices.Contains(tags.Options, CommunityTag) {
		if item.Fields == nil {
			item.Fields = map[string]CustomValue{}
		}

		item.Fields[key] = CustomValue{Type: FieldTags, Options: append(slices.Clone(tags.Options), CommunityTag)}
	}

	return item, nil
}

// guardPendingStatus refuses to move an item into or out of the pending status
// outside the moderation of the portal.
func guardPendingStatus(ctx context.Context, current Item, next Item, list OrganizationList) error {
	if current.Status == next.Status && current.ListID == next.ListID {
		return nil
	}

	if moderated, _ := ctx.Value(moderationKey{}).(bool); moderated {
		return nil
	}

	if list.IsPending(current) || list.IsPending(next) {
		return message.PortalPendingLocked.As(domain.ErrInvalid)
	}

	return nil
}

// checkPendingStatusKept refuses to remove the pending status while requests
// wait in it, or while the portal still accepts requests on the list.
func (s *OrganizationService) checkPendingStatusKept(
	ctx context.Context,
	cur, next OrganizationList,
) error {
	name, ok := cur.PendingStatusName()
	if !ok {
		return nil
	}

	renamed, kept := next.PendingStatusName()
	if kept {
		if !strings.EqualFold(renamed, name) && s.intakeGuard != nil &&
			s.intakeGuard.PortalIntakeEnabled(ctx, cur.OwnerID, cur.ID) {
			return message.PortalPendingStatusInUse.As(domain.ErrInvalid)
		}

		return nil
	}

	if s.intakeGuard != nil && s.intakeGuard.PortalIntakeEnabled(ctx, cur.OwnerID, cur.ID) {
		return message.PortalPendingStatusInUse.As(domain.ErrInvalid)
	}

	items, err := s.repository.ListItems(ctx, cur.OwnerID, cur.ID, OrganizationFilter{})
	if err != nil {
		return err
	}

	for _, item := range items {
		if !item.IsArchived() && strings.EqualFold(item.Status, name) {
			return message.PortalPendingStatusInUse.As(domain.ErrInvalid)
		}
	}

	return nil
}
