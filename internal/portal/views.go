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

// publicColumnFields are the columns that a shared view can show: only what
// the portal publishes. The filters and sorts of a view are not limited.
var publicColumnFields = []string{
	fieldTitle,
	fieldStatus,
	fieldType,
	fieldPublicID,
	fieldVotes,
	"createdAt",
	"updatedAt",
}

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

// viewLists are the lists that a view is attached to; none means it is not
// attached to a list, so it applies wherever it is shared.
func viewLists(view productivity.SavedView) []string {
	if view.Configuration != nil && len(view.Configuration.ListIDs) > 0 {
		return view.Configuration.ListIDs
	}

	if location := view.EffectiveLocation(); location != nil && location.Level == productivity.ViewLocationList {
		return []string{location.ID}
	}

	return nil
}

// appliesTo tells whether a view can be shown on a list.
func appliesTo(view productivity.SavedView, list productivity.OrganizationList) bool {
	lists := viewLists(view)

	return view.Configuration != nil && !view.IsArchived() && (len(lists) == 0 || slices.Contains(lists, list.ID))
}

// publicKind is how a visitor can read a view: a board, a table or, for any
// other kind, a list.
func publicKind(kind productivity.ViewKind) string {
	switch kind {
	case productivity.ViewBoard, productivity.ViewTable:
		return string(kind)
	default:
		return string(productivity.ViewList)
	}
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
		if err != nil || view.IsArchived() || view.Configuration == nil {
			return message.PortalViewInvalid.WrapAs(domain.ErrInvalid, err)
		}

		if err = s.coveredView(ctx, owner, value, view); err != nil {
			return err
		}
	}

	return nil
}

// coveredView refuses a view that is attached to lists, none of which the
// setting covers: it would never show.
func (s *Service) coveredView(
	ctx context.Context,
	owner string,
	value Publication,
	view productivity.SavedView,
) error {
	lists := viewLists(view)
	if len(lists) == 0 {
		return nil
	}

	for _, id := range lists {
		list, err := s.catalog.GetList(ctx, owner, id)
		if err == nil && !list.IsArchived() && value.covers(list) {
			return nil
		}
	}

	return message.PortalViewInvalid.As(domain.ErrInvalid)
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
	if err != nil || !appliesTo(view, list) {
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
			ID: view.ID, Name: view.Name, Kind: publicKind(config.Kind),
			ShowEmptyColumns: config.ShowEmptyColumns, Columns: columns,
		})
	}

	return out
}

// applyView keeps the items that a shared view shows. The filters see the
// whole item, whatever the portal publishes, but the visitor only gets the
// projection of the items that pass: what a filter reads is never returned.
func (s *Service) applyView(
	list productivity.OrganizationList,
	view productivity.SavedView,
	items []productivity.Item,
	votes map[string]int,
) []productivity.Item {
	return productivity.MatchViewWithVotes(*view.Configuration, items, list.ClosedStatuses(), s.now(), "", votes)
}

// sortItems orders the projected items by the sorts of a shared view. A sort
// may read what the portal does not publish, from the raw item.
func sortItems(
	list productivity.OrganizationList,
	items []PublicItem,
	raw map[string]productivity.Item,
	sorts []productivity.ViewSort,
) {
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
			return compareBy(sort.Field, direction, a, b, raw, statusOrder)
		})
	}
}

func compareBy(
	field string,
	direction int,
	a, b PublicItem,
	raw map[string]productivity.Item,
	statusOrder map[string]int,
) int {
	switch field {
	case fieldTitle:
		return direction * cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	case fieldPublicID:
		return direction * comparePublicID(a.PublicID, b.PublicID)
	case fieldStatus:
		return direction * cmp.Compare(statusOrder[a.Status.ID], statusOrder[b.Status.ID])
	case fieldType:
		return direction * cmp.Compare(a.Type, b.Type)
	case fieldVotes:
		return direction * cmp.Compare(a.Votes, b.Votes)
	case "dueAt":
		return compareDirected(direction, dueDay(raw[a.ID]), dueDay(raw[b.ID]))
	}

	return compareDirected(direction, rawFieldValue(raw[a.ID], field), rawFieldValue(raw[b.ID], field))
}

func dueDay(item productivity.Item) string {
	if item.DueAt == nil {
		return ""
	}

	return item.DueAt.UTC().Format("2006-01-02")
}

func rawFieldValue(item productivity.Item, ref string) string {
	value, ok := item.Fields[strings.TrimPrefix(ref, customFieldPrefix)]
	if !ok {
		return ""
	}

	return valueText(value)
}

// compareDirected reverses the order of the values, but keeps the empty ones last.
func compareDirected(direction int, a, b string) int {
	if a == "" || b == "" {
		return compareValues(a, b)
	}

	return direction * compareValues(a, b)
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
