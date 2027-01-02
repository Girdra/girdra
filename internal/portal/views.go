package portal

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// maxSharedViews bounds the views that one setting shares.
const maxSharedViews = 20

// ViewSource reads the saved views of the owner.
type ViewSource interface {
	GetView(ctx context.Context, owner, id string) (productivity.SavedView, error)
}

// EnableViews lets a setting share saved views of its lists with visitors.
func (s *Service) EnableViews(source ViewSource) { s.views = source }

// PublicColumn is a column of a shared view: a field that the portal publishes.
type PublicColumn struct {
	Field string
	Label string
}

// PublicView is a saved view that the owner shares. It carries the way to
// present the published items, never the filters themselves.
type PublicView struct {
	ID               string
	Name             string
	Kind             string
	ShowEmptyColumns bool
	Columns          []PublicColumn
}

var (
	sharedViewKinds = []productivity.ViewKind{productivity.ViewList, productivity.ViewTable, productivity.ViewBoard}
	// Only what every visitor can see may filter or sort a shared view.
	publicFilterFields = []string{fieldTitle, fieldStatus, fieldType}
	publicSortFields   = []string{"order", fieldTitle, fieldStatus, fieldType, fieldPublicID, fieldVotes}
	publicColumnFields = []string{
		fieldTitle,
		fieldStatus,
		fieldType,
		fieldPublicID,
		fieldVotes,
		"createdAt",
		"updatedAt",
	}
)

const (
	customFieldPrefix = "field:"
	fieldStatus       = "status"
	fieldTitle        = "title"
	fieldType         = "type"
	fieldPublicID     = "publicId"
	fieldVotes        = "portalVotes"
)

// fieldRefs are the custom field references that the portal publishes.
func fieldRefs(fields []productivity.FieldDefinition) []string {
	refs := make([]string, 0, len(fields))
	for _, field := range fields {
		refs = append(refs, customFieldPrefix+field.ID)
	}

	return refs
}

// sharedViewList is the only list of a view that can be shared, or empty.
func sharedViewList(view productivity.SavedView) string {
	if view.Configuration == nil {
		return ""
	}

	if len(view.Configuration.ListIDs) == 1 {
		return view.Configuration.ListIDs[0]
	}

	if location := view.EffectiveLocation(); len(view.Configuration.ListIDs) == 0 && location != nil &&
		location.Level == productivity.ViewLocationList {
		return location.ID
	}

	return ""
}

// checkView tells whether a view can be shown on a list under a setting. It is
// checked when the setting is saved and on every read, because the owner may
// change the view afterwards: a view that reads something the portal does not
// publish is refused, never silently widened.
func (s *Service) checkView(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	setting Publication,
	view productivity.SavedView,
) error {
	if view.IsArchived() || view.Configuration == nil || !slices.Contains(sharedViewKinds, view.Configuration.Kind) ||
		sharedViewList(view) != list.ID {
		return message.PortalViewInvalid.As(domain.ErrInvalid)
	}

	fields, err := s.publishedFields(ctx, owner, list.ID, setting)
	if err != nil {
		return err
	}

	published := fieldRefs(fields)
	allowed := func(base []string) func(string) bool {
		return func(field string) bool { return slices.Contains(base, field) || slices.Contains(published, field) }
	}

	if !slices.ContainsFunc(
		view.Configuration.FilterFields(),
		func(f string) bool { return !allowed(publicFilterFields)(f) },
	) &&
		!slices.ContainsFunc(view.Configuration.Sorts, func(sort productivity.ViewSort) bool {
			return !allowed(publicSortFields)(sort.Field)
		}) {
		return nil
	}

	return message.PortalViewUnsupported.As(domain.ErrInvalid)
}

// validateSharedViews checks the views of a setting that is being saved.
func (s *Service) validateSharedViews(ctx context.Context, owner string, value Publication) error {
	if len(value.ViewIDs) > maxSharedViews {
		return message.PortalSelectionTooLarge.As(domain.ErrInvalid)
	}

	if len(value.ViewIDs) == 0 {
		return nil
	}

	if s.views == nil {
		return message.PortalViewInvalid.As(domain.ErrInvalid)
	}

	for _, id := range value.ViewIDs {
		view, err := s.views.GetView(ctx, owner, id)
		if err != nil {
			return message.PortalViewInvalid.WrapAs(domain.ErrInvalid, err)
		}

		list, err := s.catalog.GetList(ctx, owner, sharedViewList(view))
		if err != nil || list.IsArchived() || !value.covers(list) {
			return message.PortalViewInvalid.As(domain.ErrInvalid)
		}

		if err = s.checkView(ctx, owner, list, value, view); err != nil {
			return err
		}
	}

	return nil
}

// sharedView resolves a view shared on a list, or not found.
func (s *Service) sharedView(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	setting Publication,
	id string,
) (productivity.SavedView, error) {
	if !slices.Contains(setting.ViewIDs, id) || s.views == nil {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	view, err := s.views.GetView(ctx, owner, id)
	if err != nil || s.checkView(ctx, owner, list, setting, view) != nil {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	return view, nil
}

// projectViews lists the views shared on a list that still pass the check.
func (s *Service) projectViews(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	setting Publication,
) []PublicView {
	out := []PublicView{}

	for _, id := range setting.ViewIDs {
		view, err := s.sharedView(ctx, owner, list, setting, id)
		if err != nil {
			continue
		}

		config := view.Configuration
		fields, _ := s.publishedFields(ctx, owner, list.ID, setting)
		allowed := append(slices.Clone(publicColumnFields), fieldRefs(fields)...)
		columns := []PublicColumn{}

		for _, column := range config.Columns {
			if slices.Contains(allowed, column.Field) {
				columns = append(columns, PublicColumn{Field: column.Field, Label: column.Label})
			}
		}

		out = append(out, PublicView{
			ID: view.ID, Name: view.Name, Kind: string(config.Kind),
			ShowEmptyColumns: config.ShowEmptyColumns, Columns: columns,
		})
	}

	return out
}

// applyView keeps the items that a shared view shows. The filters run on the
// visible items, before they are projected, and only on fields that were
// checked as published.
func (s *Service) applyView(
	list productivity.OrganizationList,
	view productivity.SavedView,
	items []productivity.Item,
) []productivity.Item {
	return productivity.MatchView(*view.Configuration, items, list.ClosedStatuses(), s.now(), "")
}

// sortItems orders the projected items by the sorts of a shared view.
func sortItems(list productivity.OrganizationList, items []PublicItem, sorts []productivity.ViewSort) {
	statusOrder := map[string]int{}
	for i, status := range list.EffectiveStatuses() {
		statusOrder[status.ID] = i
	}

	for i := len(sorts) - 1; i >= 0; i-- {
		sort := sorts[i]
		if sort.Field == "order" {
			continue
		}

		direction := 1
		if sort.Direction == "desc" {
			direction = -1
		}

		slices.SortStableFunc(items, func(a, b PublicItem) int {
			return direction * compareBy(sort.Field, a, b, statusOrder)
		})
	}
}

func compareBy(field string, a, b PublicItem, statusOrder map[string]int) int {
	switch field {
	case fieldTitle:
		return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	case fieldPublicID:
		return comparePublicID(a.PublicID, b.PublicID)
	case fieldStatus:
		return cmp.Compare(statusOrder[a.Status.ID], statusOrder[b.Status.ID])
	case fieldType:
		return cmp.Compare(a.Type, b.Type)
	case fieldVotes:
		return cmp.Compare(a.Votes, b.Votes)
	}

	return compareValues(fieldValue(a, field), fieldValue(b, field))
}

func fieldValue(item PublicItem, ref string) string {
	id := strings.TrimPrefix(ref, customFieldPrefix)

	for _, field := range item.Fields {
		if field.ID == id {
			return field.Value
		}
	}

	return ""
}

// compareValues puts numbers in numeric order, other values in text order and
// the empty ones last.
func compareValues(a, b string) int {
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}

	x, errX := strconv.ParseFloat(a, 64)
	y, errY := strconv.ParseFloat(b, 64)

	if errX == nil && errY == nil {
		return cmp.Compare(x, y)
	}

	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

// comparePublicID orders "GIR-12" after "GIR-3" by prefix, then by number.
func comparePublicID(a, b string) int {
	prefixA, numberA, _ := strings.Cut(a, "-")
	prefixB, numberB, _ := strings.Cut(b, "-")

	if c := cmp.Compare(prefixA, prefixB); c != 0 {
		return c
	}

	x, errX := strconv.Atoi(numberA)
	y, errY := strconv.Atoi(numberB)

	if errX != nil || errY != nil {
		return cmp.Compare(a, b)
	}

	return cmp.Compare(x, y)
}

// covers tells whether the node of the setting holds the list.
func (p Publication) covers(list productivity.OrganizationList) bool {
	switch p.Kind {
	case KindList:
		return list.ID == p.ID
	case KindFolder:
		return list.FolderID == p.ID
	case KindSpace:
		return list.SpaceID == p.ID
	}

	return false
}
