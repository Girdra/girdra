package productivity

import (
	"fmt"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
)

// PlanImportedItems checks source identities and orders parents before children.
// IDs and parent IDs still refer to the source; an importer must map them to
// destination IDs before creating each item. Archived parents must be archived
// only after their children have been attached. This does not reserve numbers
// or check collisions against the destination or other imported lists.
func PlanImportedItems(listID string, items []Item, maxDepth int) ([]Item, error) {
	if strings.TrimSpace(listID) == "" || strings.TrimSpace(listID) != listID ||
		maxDepth < 0 || maxDepth > maxItemHierarchyDepth {
		return nil, fmt.Errorf("%w: invalid import list or depth", domain.ErrInvalid)
	}

	if maxDepth == 0 {
		maxDepth = maxItemHierarchyDepth
	}

	byID := make(map[string]int, len(items))

	publicIDs := make(map[string]struct{}, len(items))
	for index, item := range items {
		if item.ID == "" || strings.TrimSpace(item.ID) != item.ID || item.ListID != listID {
			return nil, fmt.Errorf("%w: invalid source item identity or list", domain.ErrInvalid)
		}

		if _, exists := byID[item.ID]; exists {
			return nil, fmt.Errorf("%w: duplicate source item ID", domain.ErrInvalid)
		}

		if _, _, err := ParseItemPublicID(item.PublicID); err != nil {
			return nil, err
		}

		if _, exists := publicIDs[item.PublicID]; exists {
			return nil, fmt.Errorf("%w: duplicate public item ID", domain.ErrInvalid)
		}

		byID[item.ID] = index
		publicIDs[item.PublicID] = struct{}{}
	}

	plan := importedItemPlan{
		items: items, byID: byID, maxDepth: maxDepth,
		state: make([]uint8, len(items)), depths: make([]int, len(items)),
		ordered: make([]Item, 0, len(items)),
	}
	for index := range items {
		if err := plan.visit(index, 0); err != nil {
			return nil, err
		}
	}

	return plan.ordered, nil
}

type importedItemPlan struct {
	items    []Item
	byID     map[string]int
	maxDepth int
	state    []uint8
	depths   []int
	ordered  []Item
}

func (p *importedItemPlan) visit(index, stackDepth int) error {
	const (
		visiting = 1
		visited  = 2
	)
	if p.state[index] == visited {
		return nil
	}

	if p.state[index] == visiting {
		return fmt.Errorf("%w: cyclic imported item hierarchy", domain.ErrInvalid)
	}

	if stackDepth > p.maxDepth {
		return fmt.Errorf("%w: imported item hierarchy is too deep", domain.ErrInvalid)
	}

	p.state[index] = visiting

	item := p.items[index]
	if item.ParentID != "" {
		parent, exists := p.byID[item.ParentID]
		if !exists {
			return fmt.Errorf("%w: imported item parent is missing", domain.ErrInvalid)
		}

		if err := p.visit(parent, stackDepth+1); err != nil {
			return err
		}

		p.depths[index] = p.depths[parent] + 1
		if p.depths[index] > p.maxDepth {
			return fmt.Errorf("%w: imported item hierarchy is too deep", domain.ErrInvalid)
		}
	}

	p.state[index] = visited
	p.ordered = append(p.ordered, item)

	return nil
}
