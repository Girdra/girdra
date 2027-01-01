package productivity

import (
	"context"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

const maxItemLinkBadgeItems = 200

// ItemLinkBadge is the per-item projection of active item relations shown in
// list views. Relations whose other side is archived are ignored, so archiving
// an item hides its relations everywhere and restoring it brings them back
// without rewriting the canonical links.
type ItemLinkBadge struct {
	Related   int `json:"related"`
	BlockedBy int `json:"blockedBy"`
	Blocking  int `json:"blocking"`
}

// ItemLinkBatchReader is an optional repository capability reading the active
// relations touching several items in one query.
type ItemLinkBatchReader interface {
	ListItemLinksForItems(context.Context, string, []string) ([]ItemLink, error)
}

// ItemDependencyEvent tells that a blocking item was completed. Remaining is
// the number of still-open blockers of the dependent item.
type ItemDependencyEvent struct {
	OwnerID     string
	WorkspaceID string
	LinkID      string
	Blocker     Item
	Dependent   Item
	Remaining   int
}

// ItemDependencyNotifier delivers dependency events to the Inbox.
type ItemDependencyNotifier interface {
	NotifyItemDependencyResolved(context.Context, ItemDependencyEvent) error
}

// SetDependencyNotifier wires the Inbox adapter; without it no notification is sent.
func (s *OrganizationService) SetDependencyNotifier(notifier ItemDependencyNotifier) {
	s.dependencies = notifier
}

// ListItemLinkBadges projects the relation counters of items from one list.
// A blocker counts only while it is neither archived nor completed.
func (s *OrganizationService) ListItemLinkBadges(
	ctx context.Context, owner, listID string, itemIDs []string,
) (map[string]ItemLinkBadge, error) {
	if strings.TrimSpace(listID) == "" || len(itemIDs) == 0 || len(itemIDs) > maxItemLinkBadgeItems {
		return nil, message.SelectionInvalid.As(domain.ErrInvalid)
	}

	items, err := s.ListItems(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	inList := make(map[string]bool, len(items))
	for _, item := range items {
		inList[item.ID] = true
	}

	ids := make([]string, 0, len(itemIDs))
	result := make(map[string]ItemLinkBadge, len(itemIDs))

	for _, id := range itemIDs {
		id = strings.TrimSpace(id)
		if !inList[id] {
			return nil, domain.ErrNotFound
		}

		if _, seen := result[id]; !seen {
			result[id] = ItemLinkBadge{}
			ids = append(ids, id)
		}
	}

	links, err := s.itemLinksForItems(ctx, owner, ids)
	if err != nil {
		return nil, err
	}

	others := make([]string, 0, len(links))
	for _, link := range links {
		others = append(others, link.ItemID, link.TargetItemID)
	}

	open, err := s.openItems(ctx, owner, others)
	if err != nil {
		return nil, err
	}

	for _, link := range links {
		s.countItemLinkBadge(result, open, link)
	}

	return result, nil
}

func (s *OrganizationService) countItemLinkBadge(
	result map[string]ItemLinkBadge, open map[string]itemOpenState, link ItemLink,
) {
	source, target := open[link.ItemID], open[link.TargetItemID]
	if !source.exists || !target.exists || source.archived || target.archived {
		return
	}

	if badge, ok := result[link.ItemID]; ok {
		switch link.Kind {
		case ItemLinkBlocks:
			if target.open && source.open {
				badge.Blocking++
			}
		case ItemLinkRelated, ItemLinkDuplicate:
			badge.Related++
		case ItemLinkWeb:
		}

		result[link.ItemID] = badge
	}

	if badge, ok := result[link.TargetItemID]; ok {
		switch link.Kind {
		case ItemLinkBlocks:
			if source.open && target.open {
				badge.BlockedBy++
			}
		case ItemLinkRelated, ItemLinkDuplicate:
			badge.Related++
		case ItemLinkWeb:
		}

		result[link.TargetItemID] = badge
	}
}

type itemOpenState struct {
	exists, archived, open bool
	item                   Item
}

// openItems loads items and tells whether each is archived or still open,
// using the statuses of its own list.
func (s *OrganizationService) openItems(
	ctx context.Context, owner string, ids []string,
) (map[string]itemOpenState, error) {
	unique := make([]string, 0, len(ids))

	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}

	result := make(map[string]itemOpenState, len(unique))
	if len(unique) == 0 {
		return result, nil
	}

	items, err := s.repository.GetItemsByIDs(ctx, owner, unique)
	if err != nil {
		return nil, err
	}

	statuses := map[string][]ListStatus{}

	for _, item := range items {
		listStatuses, known := statuses[item.ListID]
		if !known {
			list, listErr := s.repository.GetOrganizationList(ctx, owner, item.ListID)
			if listErr == nil {
				listStatuses = list.EffectiveStatuses()
			}

			statuses[item.ListID] = listStatuses
		}

		result[item.ID] = itemOpenState{
			exists: true, archived: item.IsArchived(), item: item,
			open: item.CompletedAt == nil && !IsFinalStatus(listStatuses, item.Status),
		}
	}

	return result, nil
}

func (s *OrganizationService) itemLinksForItems(
	ctx context.Context, owner string, ids []string,
) ([]ItemLink, error) {
	repository, err := s.itemLinkRepository()
	if err != nil {
		return nil, err
	}

	if batch, ok := repository.(ItemLinkBatchReader); ok {
		links, batchErr := batch.ListItemLinksForItems(ctx, owner, ids)
		if batchErr != nil {
			return nil, batchErr
		}

		return relationItemLinks(links), nil
	}

	unique := map[string]ItemLink{}

	for _, id := range ids {
		links, listErr := repository.ListItemLinks(ctx, owner, id)
		if listErr != nil {
			return nil, listErr
		}

		for _, link := range links {
			if link.Inverse {
				// ListItemLinks projects inverse edges from the item point of
				// view; restore the canonical orientation.
				link.ItemID, link.TargetItemID, link.Inverse = link.TargetItemID, link.ItemID, false
			}

			unique[link.ID] = link
		}
	}

	links := make([]ItemLink, 0, len(unique))
	for _, link := range unique {
		links = append(links, link)
	}

	return relationItemLinks(links), nil
}

func relationItemLinks(links []ItemLink) []ItemLink {
	result := make([]ItemLink, 0, len(links))
	for _, link := range links {
		if link.Kind != ItemLinkWeb && link.ArchivedAt == nil && link.TargetItemID != "" {
			result = append(result, link)
		}
	}

	return result
}

// notifyResolvedDependencies tells the Inbox that the items blocked by a
// freshly completed item can move on. Delivery is best effort: the completion
// itself is already persisted and must not fail because of the Inbox.
func (s *OrganizationService) notifyResolvedDependencies(
	ctx context.Context, owner string, blocker Item, workspaceID string,
) {
	if s.dependencies == nil {
		return
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return
	}

	links, err := repository.ListItemLinks(ctx, owner, blocker.ID)
	if err != nil {
		return
	}

	for _, link := range links {
		if link.Kind != ItemLinkBlocks || link.Inverse {
			continue
		}

		dependentLinks, listErr := s.itemLinksForItems(ctx, owner, []string{link.TargetItemID})
		if listErr != nil {
			continue
		}

		ids := []string{link.TargetItemID}
		for _, candidate := range dependentLinks {
			if candidate.Kind == ItemLinkBlocks && candidate.TargetItemID == link.TargetItemID {
				ids = append(ids, candidate.ItemID)
			}
		}

		states, stateErr := s.openItems(ctx, owner, ids)
		if stateErr != nil {
			continue
		}

		dependent := states[link.TargetItemID]
		if !dependent.exists || dependent.archived || !dependent.open {
			continue
		}

		remaining := 0

		for _, candidate := range dependentLinks {
			state := states[candidate.ItemID]
			if candidate.Kind == ItemLinkBlocks && candidate.TargetItemID == link.TargetItemID &&
				candidate.ItemID != blocker.ID && state.exists && !state.archived && state.open {
				remaining++
			}
		}

		_ = s.dependencies.NotifyItemDependencyResolved(ctx, ItemDependencyEvent{
			OwnerID: owner, WorkspaceID: workspaceID, LinkID: link.ID,
			Blocker: blocker, Dependent: dependent.item, Remaining: remaining,
		})
	}
}
