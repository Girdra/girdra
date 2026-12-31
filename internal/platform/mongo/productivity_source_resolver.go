package mongo

import (
	"context"
	"errors"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/option"
	"girdra.dev/girdra/internal/productivity"
)

// ProductivitySourceResolver adapts business repositories to the productivity
// read model. Source values are resolved on demand and never persisted there.
type ProductivitySourceResolver struct {
	options option.Repository
	db      *Database
}

// NewGenericProductivitySourceResolver résout uniquement les items génériques
// et les options du référentiel. Les références d'anciens domaines métier
// retirés du produit restent lisibles et sont signalées indisponibles.
func NewGenericProductivitySourceResolver(
	options option.Repository,
	db *Database,
) *ProductivitySourceResolver {
	return &ProductivitySourceResolver{options: options, db: db}
}

func (r *ProductivitySourceResolver) ResolveSource(
	ctx context.Context, owner string, ref productivity.ResourceRef,
) (productivity.ResolvedSource, error) {
	if owner == "" || ref.ID == "" || !validProductivitySourceDomain(ref.Domain) {
		return productivity.ResolvedSource{}, domain.ErrInvalid
	}

	if ref.Domain != "item" && ref.Domain != "referentiel" {
		return productivity.ResolvedSource{Available: false}, nil
	}

	switch ref.Domain {
	case "item":
		return r.resolveOrganizationItem(ctx, owner, ref.ID)
	case "referentiel":
		return r.resolveOption(ctx, ref.ID)
	default:
		return productivity.ResolvedSource{}, domain.ErrInvalid
	}
}

// ResolveSources batches item-backed references into one owner-scoped query.
// Other source domains retain their established single-item resolver path.
func (r *ProductivitySourceResolver) ResolveSources(
	ctx context.Context,
	owner string,
	refs []productivity.ResourceRef,
) ([]productivity.ResolvedSource, error) {
	if len(refs) > 0 && owner == "" {
		return nil, domain.ErrInvalid
	}

	results := make([]productivity.ResolvedSource, len(refs))
	itemIDs := make([]string, 0, len(refs))
	itemIndexes := make([]int, 0, len(refs))

	for index, ref := range refs {
		if ref.Domain == "item" && ref.ID != "" {
			itemIndexes = append(itemIndexes, index)
			itemIDs = append(itemIDs, ref.ID)

			continue
		}

		source, err := r.ResolveSource(ctx, owner, ref)
		if err != nil {
			return nil, err
		}

		results[index] = source
	}

	if len(itemIDs) == 0 {
		return results, nil
	}

	repository := NewProductivityRepository(r.db)

	items, err := repository.GetItemsByIDs(ctx, owner, itemIDs)
	if err != nil {
		return nil, err
	}

	itemsByID := make(map[string]productivity.Item, len(items))
	for _, item := range items {
		itemsByID[item.ID] = item
	}

	listsByID := make(map[string]productivity.OrganizationList)

	for _, index := range itemIndexes {
		item, exists := itemsByID[refs[index].ID]
		if !exists {
			continue
		}

		list, loaded := listsByID[item.ListID]
		if !loaded {
			list, err = repository.GetOrganizationList(ctx, owner, item.ListID)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return nil, err
			}

			listsByID[item.ListID] = list
		}

		results[index] = productivity.ResolvedSource{
			Available: item.ArchivedAt == nil, Archived: item.ArchivedAt != nil,
			Title: item.Title, Status: item.Status,
			StatusGroup: organizationStatusGroup(list, item.Status),
			Date:        item.DueAt, CompletedAt: item.CompletedAt,
			ItemID: item.ID, ListID: item.ListID,
			ReadOnly: list.Capability == productivity.ListCapabilityProjected,
			Version:  item.Version,
		}
	}

	return results, nil
}

func (r *ProductivitySourceResolver) resolveOrganizationItem(
	ctx context.Context,
	owner, id string,
) (productivity.ResolvedSource, error) {
	repository := NewProductivityRepository(r.db)

	item, err := repository.GetItem(ctx, owner, id)
	if err != nil {
		return sourceResultOnError(err)
	}

	list, err := repository.GetOrganizationList(ctx, owner, item.ListID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return productivity.ResolvedSource{}, err
	}

	return productivity.ResolvedSource{
		Available: item.ArchivedAt == nil, Archived: item.ArchivedAt != nil,
		Title: item.Title, Status: item.Status,
		StatusGroup: organizationStatusGroup(list, item.Status),
		Date:        item.DueAt, CompletedAt: item.CompletedAt,
		ItemID: item.ID, ListID: item.ListID,
		ReadOnly: list.Capability == productivity.ListCapabilityProjected,
		Version:  item.Version,
	}, nil
}

func organizationStatusGroup(list productivity.OrganizationList, name string) productivity.StatusGroup {
	for _, status := range list.EffectiveStatuses() {
		if status.Name == name {
			return status.Group
		}
	}

	return ""
}

func (r *ProductivitySourceResolver) resolveOption(
	ctx context.Context,
	id string,
) (productivity.ResolvedSource, error) {
	value, err := r.options.Get(ctx, id)
	if err != nil {
		return sourceResultOnError(err)
	}

	return productivity.ResolvedSource{
		Available: true, Archived: value.IsArchived() || !value.Active, Title: value.Label,
	}, nil
}

func sourceResultOnError(err error) (productivity.ResolvedSource, error) {
	if errors.Is(err, domain.ErrNotFound) {
		return productivity.ResolvedSource{Available: false}, nil
	}

	return productivity.ResolvedSource{}, err
}

func validProductivitySourceDomain(value string) bool {
	switch value {
	case "referentiel", "item":
		return true
	default:
		return false
	}
}
