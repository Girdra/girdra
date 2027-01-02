// Package portal publishes part of the backlog to anonymous visitors.
//
// Nothing is public by default. A publication setting is declared on a space,
// a folder or a list, applies to everything below it, and the most precise
// setting wins. The setting also says what is visible: which statuses, item
// types and custom fields, and whether the description is shown. The public
// read side only ever returns the projections defined here, never an item or a
// comment of the internal model, and it answers "not found" for everything
// that is not published, so that nothing reveals what exists.
package portal

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// NodeKind is the level of the hierarchy that carries a publication setting.
type NodeKind string

const (
	KindSpace  NodeKind = "space"
	KindFolder NodeKind = "folder"
	KindList   NodeKind = "list"
)

// PendingStatusID is the status of the requests that wait for moderation. An
// item in it is never public, whatever the publication setting says.
const PendingStatusID = productivity.PortalPendingStatusID

const (
	maxSelection = 100
	maxPublished = 500
)

var nodeIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,99}$`)

// Publication is the setting of one node.
type Publication struct {
	Kind NodeKind
	ID   string
	// Published false hides the node, and everything below it that does not
	// declare its own setting, even when a parent is published.
	Published bool
	// StatusIDs, ItemTypes, ItemPrefixes and FieldIDs narrow what is visible; empty
	// means all statuses, all item types, all item prefixes and no custom field.
	StatusIDs       []string
	ItemTypes       []string
	ItemPrefixes    []string
	FieldIDs        []string
	ShowDescription bool
	// ShowClosed publishes the statuses of the group closed (archived, won't do),
	// which are hidden by default. A status chosen in StatusIDs is always kept.
	ShowClosed bool
	// AcceptRequests lets signed-in visitors send requests to the list: they
	// wait in the pending status until the owner moderates them.
	AcceptRequests bool
	// AcceptComments lets signed-in visitors write in the public thread of the
	// published items. The thread is read whenever an item is published.
	AcceptComments bool
	// RulesURL is the address of the code of conduct and of the moderation rules
	// that the portal links to. It is a plain https address, or empty.
	RulesURL string
	// ViewIDs are the saved views of the lists that the portal offers as tabs
	// (list, board, table). None by default.
	ViewIDs   []string
	UpdatedAt time.Time
}

// Repository stores the settings of an owner.
type Repository interface {
	ListPublications(ctx context.Context, owner string) ([]Publication, error)
	SavePublication(ctx context.Context, owner string, value Publication) error
	DeletePublication(ctx context.Context, owner string, kind NodeKind, id string) error
}

// Catalog is the read model of the backlog that the portal projects.
type Catalog interface {
	ListLists(
		ctx context.Context,
		owner string,
		f productivity.OrganizationFilter,
	) ([]productivity.OrganizationList, error)
	GetList(ctx context.Context, owner, id string) (productivity.OrganizationList, error)
	ListItems(ctx context.Context, owner, listID string, f productivity.OrganizationFilter) ([]productivity.Item, error)
	GetItem(ctx context.Context, owner, id string) (productivity.Item, error)
	GetItemByPublicID(ctx context.Context, owner, publicID string) (productivity.Item, error)
	ListFields(
		ctx context.Context,
		owner, listID string,
		f productivity.OrganizationFilter,
	) ([]productivity.FieldDefinition, error)
}

// Service manages the settings and serves the public projections.
type Service struct {
	repo    Repository
	catalog Catalog
	hosts   HostRepository
	cache   *hostCache
	now     func() time.Time

	comments   CommentStore
	engagement EngagementStore
	captcha    Captcha
	requests   RequestRepository
	intake     Intake
	views      ViewSource
	notifier   RequestNotifier
	addresses  *addressLimiter
}

// NewService builds the service.
func NewService(repo Repository, hosts HostRepository, catalog Catalog) *Service {
	return &Service{repo: repo, hosts: hosts, catalog: catalog, cache: &hostCache{}, now: time.Now}
}

// PublicStatus is a status as visitors see it.
type PublicStatus struct {
	ID    string
	Name  string
	Color string
	Group string
}

// PublicList is a published list.
type PublicList struct {
	ID          string
	Name        string
	Description string
	Icon        string
	Color       string
	Statuses    []PublicStatus
	Types       []string
	// AcceptsRequests tells the portal to offer the request form.
	AcceptsRequests bool
	// AcceptsComments tells the portal to offer the comment form.
	AcceptsComments bool
	RulesURL        string
	// Views are the saved views that the owner shares on the list.
	Views []PublicView
}

// PublicField is the value of a published custom field.
type PublicField struct {
	ID    string
	Name  string
	Type  string
	Value string
}

// PublicItem is a published item.
type PublicItem struct {
	ID          string
	PublicID    string
	ListID      string
	Type        string
	Title       string
	Description string
	Status      PublicStatus
	Fields      []PublicField
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Votes is computed from the votes of visitors; it is never stored.
	Votes int
	Voted bool
}

// List returns the settings, for the owner who manages them.
func (s *Service) List(ctx context.Context, owner string) ([]Publication, error) {
	return s.repo.ListPublications(ctx, owner)
}

// maxRulesURL bounds the address of the rules.
const maxRulesURL = 500

// cleanRulesURL accepts an empty value or a plain https address: no other
// scheme, no credentials and no space, since the portal shows it as a link.
func cleanRulesURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > maxRulesURL || parsed.Scheme != "https" || parsed.Host == "" ||
		parsed.User != nil || strings.ContainsAny(raw, " \t\r\n") {
		return "", message.PortalRulesURLInvalid.As(domain.ErrInvalid)
	}

	return parsed.String(), nil
}

// Save validates and stores the setting of a node.
func (s *Service) Save(ctx context.Context, owner string, value Publication) (Publication, error) {
	switch value.Kind {
	case KindSpace, KindFolder, KindList:
	default:
		return Publication{}, message.PortalKindInvalid.As(domain.ErrInvalid)
	}

	if !nodeIDPattern.MatchString(value.ID) {
		return Publication{}, message.PortalNodeInvalid.As(domain.ErrInvalid)
	}

	if value.Kind == KindList {
		if _, err := s.catalog.GetList(ctx, owner, value.ID); err != nil {
			return Publication{}, message.PortalNodeInvalid.WrapAs(domain.ErrInvalid, err)
		}
	}

	rules, err := cleanRulesURL(value.RulesURL)
	if err != nil {
		return Publication{}, err
	}

	value.RulesURL = rules
	value.StatusIDs = cleanSet(value.StatusIDs)
	value.ItemTypes = cleanSet(value.ItemTypes)
	value.ItemPrefixes = cleanSet(value.ItemPrefixes)

	for _, prefix := range value.ItemPrefixes {
		if err := productivity.ValidateItemPrefix(prefix); err != nil {
			return Publication{}, err
		}
	}

	value.FieldIDs = cleanSet(value.FieldIDs)
	value.ViewIDs = cleanSet(value.ViewIDs)

	if len(value.StatusIDs) > maxSelection || len(value.ItemTypes) > maxSelection ||
		len(value.ItemPrefixes) > maxSelection || len(value.FieldIDs) > maxSelection {
		return Publication{}, message.PortalSelectionTooLarge.As(domain.ErrInvalid)
	}

	if slices.Contains(value.StatusIDs, PendingStatusID) {
		return Publication{}, message.PortalPendingNotPublishable.As(domain.ErrInvalid)
	}

	if err = s.validateSharedViews(ctx, owner, value); err != nil {
		return Publication{}, err
	}

	current, err := s.repo.ListPublications(ctx, owner)
	if err != nil {
		return Publication{}, err
	}

	if len(current) >= maxPublished && !slices.ContainsFunc(current, sameNode(value.Kind, value.ID)) {
		return Publication{}, message.PortalSelectionTooLarge.As(domain.ErrInvalid)
	}

	value.UpdatedAt = s.now().UTC()

	if err = s.repo.SavePublication(ctx, owner, value); err != nil {
		return Publication{}, err
	}

	return value, nil
}

// Remove deletes the setting of a node, which then inherits again.
func (s *Service) Remove(ctx context.Context, owner string, kind NodeKind, id string) error {
	return s.repo.DeletePublication(ctx, owner, kind, id)
}

func sameNode(kind NodeKind, id string) func(Publication) bool {
	return func(p Publication) bool { return p.Kind == kind && p.ID == id }
}

func cleanSet(values []string) []string {
	out := make([]string, 0, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}

	return out
}

// Effective returns the setting that applies to a list: its own, else its
// folder's, else its space's. The boolean is false when nothing is published.
func Effective(settings []Publication, list productivity.OrganizationList) (Publication, bool) {
	find := func(kind NodeKind, id string) (Publication, bool) {
		if id == "" {
			return Publication{}, false
		}

		i := slices.IndexFunc(settings, sameNode(kind, id))
		if i < 0 {
			return Publication{}, false
		}

		return settings[i], true
	}

	for _, candidate := range []struct {
		kind NodeKind
		id   string
	}{{KindList, list.ID}, {KindFolder, list.FolderID}, {KindSpace, list.SpaceID}} {
		if setting, ok := find(candidate.kind, candidate.id); ok {
			return setting, setting.Published
		}
	}

	return Publication{}, false
}

func publicStatus(list productivity.OrganizationList, name string) PublicStatus {
	for _, status := range list.EffectiveStatuses() {
		if status.Name == name {
			return PublicStatus{ID: status.ID, Name: status.Name, Color: status.Color, Group: string(status.Group)}
		}
	}

	return PublicStatus{Name: name}
}

// statusAllowed tells whether a status is published. The pending status never
// is; a list of statuses in the setting decides alone; otherwise the closed
// statuses are hidden unless the setting asks for them.
func (p Publication) statusAllowed(id string, group productivity.StatusGroup) bool {
	if id == PendingStatusID {
		return false
	}

	if len(p.StatusIDs) > 0 {
		return slices.Contains(p.StatusIDs, id)
	}

	return p.ShowClosed || group != productivity.StatusClosed
}

func (p Publication) statusVisible(list productivity.OrganizationList, name string) bool {
	status := publicStatus(list, name)

	return p.statusAllowed(status.ID, productivity.StatusGroup(status.Group))
}

func (p Publication) itemVisible(list productivity.OrganizationList, item productivity.Item) bool {
	if item.IsArchived() || item.ListID != list.ID || !p.statusVisible(list, item.Status) {
		return false
	}

	if len(p.ItemTypes) > 0 && !slices.Contains(p.ItemTypes, item.Type) {
		return false
	}

	return len(p.ItemPrefixes) == 0 || slices.Contains(p.ItemPrefixes, productivity.PublicIDPrefix(item.PublicID))
}

// Lists returns the published lists.
func (s *Service) Lists(ctx context.Context, owner string) ([]PublicList, error) {
	settings, err := s.repo.ListPublications(ctx, owner)
	if err != nil {
		return nil, err
	}

	if len(settings) == 0 {
		return []PublicList{}, nil
	}

	archived := false

	lists, err := s.catalog.ListLists(ctx, owner, productivity.OrganizationFilter{Archived: &archived})
	if err != nil {
		return nil, err
	}

	out := make([]PublicList, 0)

	for _, list := range lists {
		setting, ok := Effective(settings, list)
		if !ok || list.IsArchived() {
			continue
		}

		out = append(out, s.projectList(ctx, owner, list, setting))
	}

	return out, nil
}

func (s *Service) projectList(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	setting Publication,
) PublicList {
	result := PublicList{
		ID:              list.ID,
		Name:            list.Name,
		Description:     list.Description,
		Icon:            list.Icon,
		Color:           list.Color,
		Statuses:        []PublicStatus{},
		Types:           slices.Clone(setting.ItemTypes),
		AcceptsRequests: setting.AcceptRequests,
		AcceptsComments: setting.AcceptComments,
		RulesURL:        setting.RulesURL,
		Views:           s.projectViews(ctx, owner, list, setting),
	}

	for _, status := range list.EffectiveStatuses() {
		if !setting.statusAllowed(status.ID, status.Group) {
			continue
		}

		result.Statuses = append(result.Statuses, PublicStatus{
			ID: status.ID, Name: status.Name, Color: status.Color, Group: string(status.Group),
		})
	}

	if result.Types == nil {
		result.Types = []string{}
	}

	return result
}

// published resolves a list and the setting that publishes it, or not found.
func (s *Service) published(
	ctx context.Context,
	owner, listID string,
) (productivity.OrganizationList, Publication, error) {
	settings, err := s.repo.ListPublications(ctx, owner)
	if err != nil {
		return productivity.OrganizationList{}, Publication{}, err
	}

	list, err := s.catalog.GetList(ctx, owner, listID)
	if err != nil || list.IsArchived() {
		return productivity.OrganizationList{}, Publication{}, domain.ErrNotFound
	}

	setting, ok := Effective(settings, list)
	if !ok {
		return productivity.OrganizationList{}, Publication{}, domain.ErrNotFound
	}

	return list, setting, nil
}

// ActiveStatuses is the value of the status filter that keeps the items of the
// statuses in the group active, whatever their names.
const ActiveStatuses = "@active"

// Items returns the published items of a published list, optionally of one status.
func (s *Service) Items(ctx context.Context, owner, listID, statusID string) ([]PublicItem, error) {
	result, err := s.viewItems(ctx, owner, listID, statusID, "")

	return result.items, err
}

// viewResult is what the items of a list, narrowed by a shared view, come with.
type viewResult struct {
	items []PublicItem
	view  *productivity.SavedView
	list  productivity.OrganizationList
	// raw are the whole items by ID, for the sorts of a view; they never leave the service.
	raw map[string]productivity.Item
}

// viewItems is Items, narrowed by a shared view when viewID is set. The filters
// of a view read the whole item, but only the projection of the items that pass
// is returned.
func (s *Service) viewItems(ctx context.Context, owner, listID, statusID, viewID string) (viewResult, error) {
	list, setting, err := s.published(ctx, owner, listID)
	if err != nil {
		return viewResult{}, err
	}

	result := viewResult{list: list}

	if viewID != "" {
		shared, viewErr := s.sharedView(ctx, owner, list, setting, viewID)
		if viewErr != nil {
			return viewResult{}, viewErr
		}

		result.view = &shared
	}

	archived := false

	items, err := s.catalog.ListItems(ctx, owner, list.ID, productivity.OrganizationFilter{Archived: &archived})
	if err != nil {
		return viewResult{}, err
	}

	fields, err := s.publishedFields(ctx, owner, list.ID, setting)
	if err != nil {
		return viewResult{}, err
	}

	items = slices.DeleteFunc(items, func(item productivity.Item) bool { return !setting.itemVisible(list, item) })

	if result.view != nil {
		if items, err = s.narrowByView(ctx, owner, list, *result.view, items, fields, setting); err != nil {
			return viewResult{}, err
		}

		result.raw = make(map[string]productivity.Item, len(items))
		for _, item := range items {
			result.raw[item.ID] = item
		}
	}

	result.items = make([]PublicItem, 0, len(items))

	for _, item := range items {
		projected := projectItem(list, setting, item, fields)
		if statusID == ActiveStatuses && projected.Status.Group != string(productivity.StatusActive) {
			continue
		}

		if statusID != "" && statusID != ActiveStatuses && projected.Status.ID != statusID {
			continue
		}

		result.items = append(result.items, projected)
	}

	return result, nil
}

// narrowByView keeps the visible items that a shared view shows, with the votes
// for the filter on them.
func (s *Service) narrowByView(
	ctx context.Context,
	owner string,
	list productivity.OrganizationList,
	view productivity.SavedView,
	items []productivity.Item,
	fields []productivity.FieldDefinition,
	setting Publication,
) ([]productivity.Item, error) {
	var votes map[string]int

	if s.engagement != nil {
		projected := make([]PublicItem, 0, len(items))
		for _, item := range items {
			projected = append(projected, projectItem(list, setting, item, fields))
		}

		counted, err := s.annotate(ctx, owner, projected)
		if err != nil {
			return nil, err
		}

		votes = make(map[string]int, len(counted))
		for _, item := range counted {
			votes[item.ID] = item.Votes
		}
	}

	return s.applyView(list, view, items, votes), nil
}

// Page sizes of the public list of items.
const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// ItemPage is a page of published items, with the number of all of them.
type ItemPage struct {
	Items      []PublicItem
	Total      int
	NextCursor string
}

// ItemsPage returns a page of the published items of a list. The cursor is the
// opaque value of the previous page; an empty one starts from the first item.
func (s *Service) ItemsPage(
	ctx context.Context,
	owner, listID, statusID string,
	limit int,
	cursor string,
) (ItemPage, error) {
	return s.ItemsPageSorted(ctx, owner, listID, statusID, "", false, limit, cursor)
}

// ItemsPageSorted is ItemsPage, with the computed votes on every item and,
// when byVotes is set, the most voted items first. A view id narrows and sorts
// the items by a view that the owner shares, or answers not found.
func (s *Service) ItemsPageSorted(
	ctx context.Context,
	owner, listID, statusID, viewID string,
	byVotes bool,
	limit int,
	cursor string,
) (ItemPage, error) {
	result, err := s.viewItems(ctx, owner, listID, statusID, viewID)
	if err != nil {
		return ItemPage{}, err
	}

	all := result.items

	if all, err = s.annotate(ctx, owner, all); err != nil {
		return ItemPage{}, err
	}

	if result.view != nil {
		sortItems(result.list, all, result.raw, result.view.Configuration.Sorts)
	}

	if byVotes {
		slices.SortStableFunc(all, func(a, b PublicItem) int { return b.Votes - a.Votes })
	}

	if limit <= 0 {
		limit = DefaultPageSize
	}

	limit = min(limit, MaxPageSize)

	start := 0

	if cursor != "" {
		start, err = strconv.Atoi(cursor)
		if err != nil || start < 0 {
			return ItemPage{}, message.PortalCursorInvalid.As(domain.ErrInvalid)
		}
	}

	start = min(start, len(all))
	end := min(start+limit, len(all))
	page := ItemPage{Items: all[start:end], Total: len(all)}

	if end < len(all) {
		page.NextCursor = strconv.Itoa(end)
	}

	return page, nil
}

// Item returns one published item.
func (s *Service) Item(ctx context.Context, owner, id string) (PublicItem, error) {
	item, err := s.catalog.GetItem(ctx, owner, id)
	if err != nil {
		return PublicItem{}, domain.ErrNotFound
	}

	list, setting, err := s.published(ctx, owner, item.ListID)
	if err != nil || !setting.itemVisible(list, item) {
		return PublicItem{}, domain.ErrNotFound
	}

	fields, err := s.publishedFields(ctx, owner, list.ID, setting)
	if err != nil {
		return PublicItem{}, err
	}

	return projectItem(list, setting, item, fields), nil
}

var publishableField = map[productivity.FieldType]bool{
	productivity.FieldText: true, productivity.FieldNumber: true, productivity.FieldDate: true,
	productivity.FieldCheckbox: true, productivity.FieldSelect: true, productivity.FieldMultiSelect: true,
	productivity.FieldTags: true,
}

func (s *Service) publishedFields(
	ctx context.Context,
	owner, listID string,
	setting Publication,
) ([]productivity.FieldDefinition, error) {
	if len(setting.FieldIDs) == 0 {
		return nil, nil
	}

	archived := false

	definitions, err := s.catalog.ListFields(ctx, owner, listID, productivity.OrganizationFilter{Archived: &archived})
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(definitions, func(field productivity.FieldDefinition) bool {
		return !slices.Contains(setting.FieldIDs, field.ID) || !publishableField[field.Type] || field.IsArchived()
	}), nil
}

func projectItem(
	list productivity.OrganizationList,
	setting Publication,
	item productivity.Item,
	fields []productivity.FieldDefinition,
) PublicItem {
	result := PublicItem{
		ID: item.ID, PublicID: item.PublicID, ListID: item.ListID, Type: item.Type, Title: item.Title,
		Status: publicStatus(list, item.Status), Fields: []PublicField{},
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
	if setting.ShowDescription {
		result.Description = item.Description
	}

	for _, field := range fields {
		value, ok := item.Fields[field.ID]
		if !ok {
			continue
		}

		if text := valueText(value); text != "" {
			result.Fields = append(
				result.Fields,
				PublicField{ID: field.ID, Name: field.Name, Type: string(field.Type), Value: text},
			)
		}
	}

	return result
}

func valueText(value productivity.CustomValue) string {
	switch value.Type {
	case productivity.FieldText:
		return value.Text
	case productivity.FieldNumber:
		if value.Number != nil {
			return formatNumber(*value.Number)
		}
	case productivity.FieldDate:
		if value.Date != nil {
			return value.Date.UTC().Format("2006-01-02")
		}
	case productivity.FieldCheckbox:
		if value.Checkbox != nil && *value.Checkbox {
			return "true"
		}

		return "false"
	case productivity.FieldSelect:
		return value.Option
	case productivity.FieldMultiSelect, productivity.FieldTags:
		return strings.Join(value.Options, ", ")
	}

	return ""
}

func formatNumber(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
