package productivity

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

type ResourceRef struct {
	Domain string `json:"domain" jsonschema:"Domaine de la ressource référencée."`
	ID     string `json:"id"     jsonschema:"Identifiant explicite de la ressource."`
}

const followUpListDomain = "follow_up_list"

// RelationValue keeps the durable identity independent from its display
// projection. Label and Available are optional for requests and old documents.
type RelationValue struct {
	Domain    string `json:"domain"`
	ID        string `json:"id"`
	Label     string `json:"label,omitempty"`
	Available *bool  `json:"available,omitempty"`
	Archived  *bool  `json:"archived,omitempty"`
}

// ViewLocationList attaches a view to one list; folders, spaces and the
// "everything" level arrive with the persisted hierarchy.
const ViewLocationList = "list"

// ViewLocationTemplate marks a view model: a configuration saved apart from any
// list, applied to a list by creating a new view from it. Its configuration
// keeps the source list so that list-specific fields can be matched again.
const ViewLocationTemplate = "template"

const maxViewIconLength = 40

var viewIconPattern = regexp.MustCompile(`^[a-z0-9-]*$`)

// ViewLocation attaches a saved view to a place of the hierarchy.
type ViewLocation struct {
	Level string `json:"level"`
	// ID names the list; a view model (level "template") has none, so it is optional.
	ID string `json:"id,omitempty"`
}

type SavedView struct {
	ID            string
	OwnerID       string
	Name          string
	Domain        string
	Filters       map[string]string
	Sort          string
	GroupBy       string
	Density       string
	Configuration *ViewConfiguration
	// Location is optional: a view without location is attached to the single
	// list of its configuration, so existing documents need no migration.
	Location  *ViewLocation
	Pinned    bool
	Protected bool
	Default   bool
	Icon      string
	Order     int
	Version   uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

const maxViewOrder = 10000

const (
	configurationDensityComfortable = "comfortable"
	legacyDensityComfortable        = "confortable"
	configurationDensityCompact     = "compact"
)

type FollowUpList struct {
	ID          string
	OwnerID     string
	Name        string
	Description string
	Domain      string
	Order       int
	Resources   []ResourceRef
	Version     uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ItemTemplate stores versioned defaults independently from operational lists.
type ItemTemplate struct {
	ID                  string            `json:"id"`
	OwnerID             string            `json:"ownerId"`
	WorkspaceID         string            `json:"workspaceId"`
	Name                string            `json:"name"`
	ItemType            string            `json:"itemType"`
	Description         string            `json:"description"`
	Body                string            `json:"body"`
	DefaultStatus       string            `json:"defaultStatus"`
	Fields              []FieldDefinition `json:"fields"`
	Relations           []ResourceRef     `json:"relations"`
	RecurrenceFrequency string            `json:"recurrenceFrequency,omitempty"`
	RecurrenceInterval  int               `json:"recurrenceInterval,omitempty"`
	// Checklists are copied, unticked, into items created from the template.
	Checklists []Checklist `json:"checklists,omitempty"`
	Version    uint64      `json:"version"`
	Provenance string      `json:"provenance,omitempty"`
	domain.Archive
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TaskType classifies tasks within a workspace.
// BaseTaskTypeName is the legacy unconfigured item type used by the default
// creation paths.
const BaseTaskTypeName = "task"

type TaskType struct {
	ID              string   `json:"id"`
	OwnerID         string   `json:"ownerId"`
	WorkspaceID     string   `json:"workspaceId"`
	Name            string   `json:"name"`
	SingularName    string   `json:"singularName"`
	PluralName      string   `json:"pluralName"`
	Icon            string   `json:"icon,omitempty"`
	Description     string   `json:"description,omitempty"`
	Order           int      `json:"order"`
	Color           string   `json:"color,omitempty"`
	Statuses        []string `json:"statuses"`
	Fields          []string `json:"fields"`
	DefaultForLists bool     `json:"defaultForLists"`
	Active          bool     `json:"active"`
	Version         uint64   `json:"version"`
	Provenance      string   `json:"provenance,omitempty"`
	domain.Archive
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ProductivityConfigurationRepository interface {
	CreateItemTemplate(context.Context, ItemTemplate) error
	GetItemTemplate(context.Context, string, string) (ItemTemplate, error)
	ListItemTemplates(context.Context, string, string, *bool) ([]ItemTemplate, error)
	UpdateItemTemplate(context.Context, ItemTemplate) error
	CreateTaskType(context.Context, TaskType) error
	GetTaskType(context.Context, string, string) (TaskType, error)
	ListTaskTypes(context.Context, string, string, *bool) ([]TaskType, error)
	UpdateTaskType(context.Context, TaskType) error
}

// TaskTypeRetirementRepository atomically replaces all persisted references to a
// task type or the legacy base type.
type TaskTypeRetirementRepository interface {
	ReplaceTaskTypeReferences(context.Context, TaskType, TaskType, time.Time) (TaskType, error)
	ReplaceBaseTaskTypeReferences(
		context.Context,
		string,
		string,
		TaskType,
		time.Time,
	) (TaskType, error)
}

func (v ItemTemplate) Validate() error {
	if err := validateOwner(v.OwnerID); err != nil {
		return err
	}

	if strings.TrimSpace(v.WorkspaceID) == "" || strings.TrimSpace(v.Name) == "" ||
		strings.TrimSpace(v.ItemType) == "" || v.Version == 0 {
		return fmt.Errorf("%w: modèle d’item invalide", domain.ErrInvalid)
	}

	if v.RecurrenceFrequency != "" {
		if v.RecurrenceFrequency != "daily" && v.RecurrenceFrequency != "weekly" &&
			v.RecurrenceFrequency != "monthly" && v.RecurrenceFrequency != "yearly" ||
			v.RecurrenceInterval < 1 {
			return fmt.Errorf("%w: récurrence de modèle invalide", domain.ErrInvalid)
		}
	} else if v.RecurrenceInterval != 0 {
		return fmt.Errorf("%w: intervalle sans fréquence de modèle", domain.ErrInvalid)
	}

	for _, relation := range v.Relations {
		if !validDomain(relation.Domain) || strings.TrimSpace(relation.ID) == "" {
			return fmt.Errorf("%w: relation invalide", domain.ErrInvalid)
		}
	}

	return nil
}

func (v TaskType) Validate() error {
	if err := validateOwner(v.OwnerID); err != nil {
		return err
	}

	if strings.TrimSpace(v.WorkspaceID) == "" || strings.TrimSpace(v.Name) == "" ||
		strings.TrimSpace(v.SingularName) == "" || strings.TrimSpace(v.PluralName) == "" ||
		v.Order < 0 || v.Version == 0 {
		return fmt.Errorf("%w: type de tâche invalide", domain.ErrInvalid)
	}

	return nil
}

func validDomain(v string) bool {
	switch v {
	case "purchases",
		"quotes",
		canonicalBudgetListID,
		"payments",
		"patrimony",
		"maintenance",
		canonicalReferentielListID,
		"item",
		followUpListDomain:
		return true
	default:
		return false
	}
}

func validateOwner(owner string) error {
	if err := domain.RequireText("ownerId", owner); err != nil {
		return err
	}

	if strings.TrimSpace(owner) != owner {
		return fmt.Errorf("%w: ownerId invalide", domain.ErrInvalid)
	}

	return nil
}

func (v SavedView) Validate() error {
	if err := validateOwner(v.OwnerID); err != nil {
		return err
	}

	if err := domain.RequireText("name", v.Name); err != nil {
		return err
	}

	if !validDomain(v.Domain) {
		return fmt.Errorf("%w: domain invalide", domain.ErrInvalid)
	}

	if v.Density != legacyDensityComfortable && v.Density != configurationDensityComfortable &&
		v.Density != configurationDensityCompact {
		return fmt.Errorf("%w: density invalide", domain.ErrInvalid)
	}

	if v.Configuration != nil {
		if err := ValidateViewConfiguration(*v.Configuration); err != nil {
			return err
		}
	}

	if err := v.validatePresentation(); err != nil {
		return err
	}

	if v.Version == 0 {
		return fmt.Errorf("%w: version invalide", domain.ErrInvalid)
	}

	return nil
}

func (v SavedView) validatePresentation() error {
	if v.Location != nil && !validViewLocation(*v.Location) {
		return fmt.Errorf("%w: emplacement de vue invalide", domain.ErrInvalid)
	}

	if v.IsTemplate() && (v.Default || v.Pinned) {
		return fmt.Errorf("%w: un modèle de vue ne peut être ni par défaut ni épinglé", domain.ErrInvalid)
	}

	if len(v.Icon) > maxViewIconLength || !viewIconPattern.MatchString(v.Icon) {
		return fmt.Errorf("%w: icône de vue invalide", domain.ErrInvalid)
	}

	if v.Order < 0 || v.Order > maxViewOrder {
		return fmt.Errorf("%w: ordre de vue invalide", domain.ErrInvalid)
	}

	if v.Default && v.EffectiveLocation() == nil {
		return fmt.Errorf("%w: une vue par défaut exige un emplacement", domain.ErrInvalid)
	}

	return nil
}

func validViewLocation(location ViewLocation) bool {
	switch location.Level {
	case ViewLocationList:
		return strings.TrimSpace(location.ID) != "" && strings.TrimSpace(location.ID) == location.ID
	case ViewLocationTemplate:
		return location.ID == ""
	default:
		return false
	}
}

// IsTemplate reports whether the view is a view model rather than a view of a list.
func (v SavedView) IsTemplate() bool {
	return v.Location != nil && v.Location.Level == ViewLocationTemplate
}

// EffectiveLocation returns the explicit location, or the single list targeted
// by the configuration for views created before locations existed.
func (v SavedView) EffectiveLocation() *ViewLocation {
	if v.Location != nil {
		return v.Location
	}

	if v.Configuration != nil && len(v.Configuration.ListIDs) == 1 {
		return &ViewLocation{Level: ViewLocationList, ID: v.Configuration.ListIDs[0]}
	}

	return nil
}

func sameLocation(a, b *ViewLocation) bool {
	return a != nil && b != nil && a.Level == b.Level && a.ID == b.ID
}

func (v FollowUpList) Validate() error {
	if err := validateOwner(v.OwnerID); err != nil {
		return err
	}

	if err := domain.RequireText("name", v.Name); err != nil {
		return err
	}

	if !validDomain(v.Domain) {
		return fmt.Errorf("%w: domain invalide", domain.ErrInvalid)
	}

	if v.Version == 0 {
		return fmt.Errorf("%w: version invalide", domain.ErrInvalid)
	}

	for _, r := range v.Resources {
		if !validDomain(r.Domain) || strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("%w: ressource référencée invalide", domain.ErrInvalid)
		}
	}

	return nil
}

type SavedViewRepository interface {
	CreateView(context.Context, SavedView) error
	GetView(context.Context, string, string) (SavedView, error)
	ListViews(context.Context, string, Filter) ([]SavedView, error)
	UpdateView(context.Context, SavedView) error
}
type StandardViewRepository interface {
	EnsureView(context.Context, SavedView) (SavedView, bool, error)
}
type FollowUpListRepository interface {
	CreateList(context.Context, FollowUpList) error
	GetList(context.Context, string, string) (FollowUpList, error)
	ListLists(context.Context, string, Filter) ([]FollowUpList, error)
	UpdateList(context.Context, FollowUpList) error
}
type Filter struct {
	Archived *bool
	Domain   string
}

// NormalizeLegacyViewDensity preserves older documents that used the
// configuration spelling in the legacy field while keeping the public legacy
// contract canonical.
func NormalizeLegacyViewDensity(value string) string {
	if value == configurationDensityComfortable {
		return legacyDensityComfortable
	}

	return value
}

type Service struct {
	views          SavedViewRepository
	lists          FollowUpListRepository
	dashboards     DashboardRepository
	organization   OrganizationRepository
	sourceResolver SourceResolver
	clock          domain.Clock
}

func NewService(
	views SavedViewRepository,
	lists FollowUpListRepository,
	clock domain.Clock,
	resolvers ...SourceResolver,
) *Service {
	s := &Service{views: views, lists: lists, clock: clock}
	if len(resolvers) > 0 {
		s.sourceResolver = resolvers[0]
	}
	// The Mongo productivity adapter implements all productivity ports. Keeping
	// these optional preserves lightweight service tests and legacy deployments.
	s.dashboards, _ = views.(DashboardRepository)
	s.organization, _ = views.(OrganizationRepository)

	return s
}

func (s *Service) CreateView(
	ctx context.Context,
	owner, name, domainName string,
	filters map[string]string,
	sort, group, density string,
	configurations ...*ViewConfiguration,
) (SavedView, error) {
	v := SavedView{
		OwnerID: owner,
		Name:    name,
		Domain:  domainName,
		Filters: filters,
		Sort:    sort,
		GroupBy: group,
		Density: density,
	}
	if len(configurations) > 0 {
		v.Configuration = configurations[0]
	}

	return s.CreateSavedView(ctx, v)
}

// CreateSavedView stores a new view. Identity, version and timestamps are
// assigned here; the caller provides the user-editable attributes.
func (s *Service) CreateSavedView(ctx context.Context, v SavedView) (SavedView, error) {
	if v.ID == "" {
		v.ID = uuid.NewV7().String()
	}

	v.Name = strings.TrimSpace(v.Name)
	v.Version = 1
	v.CreatedAt = s.clock.Now().UTC()
	v.UpdatedAt = v.CreatedAt
	v.Density = NormalizeLegacyViewDensity(v.Density)

	if err := v.Validate(); err != nil {
		return SavedView{}, err
	}

	if err := validateStandardViewIdentity(v); err != nil {
		return SavedView{}, err
	}

	if err := s.views.CreateView(ctx, v); err != nil {
		return SavedView{}, err
	}

	s.releaseDefault(ctx, v)

	return v, nil
}

// StandardViewID is the stable identity for an editable default view on a list.
func StandardViewID(listID string, kind ViewKind) string {
	return fmt.Sprintf("house:install:%s:%s", listID, kind)
}

func IsStandardViewID(id string) bool {
	_, _, ok := StandardViewIdentity(id)

	return ok
}

// StandardViewIdentity extracts the list and presentation kind from a stable
// standard view ID. List IDs may themselves contain colons.
func StandardViewIdentity(id string) (string, ViewKind, bool) {
	const prefix = "house:install:"
	if !strings.HasPrefix(id, prefix) {
		return "", "", false
	}

	rest := strings.TrimPrefix(id, prefix)

	for _, kind := range []ViewKind{ViewList, ViewBoard, ViewTable} {
		suffix := ":" + string(kind)
		if strings.HasSuffix(rest, suffix) {
			listID := strings.TrimSuffix(rest, suffix)
			if listID != "" {
				return listID, kind, true
			}
		}
	}

	return "", "", false
}

func validateStandardViewIdentity(v SavedView) error {
	listID, kind, ok := StandardViewIdentity(v.ID)
	if !ok {
		return nil
	}

	location := v.EffectiveLocation()
	if v.Configuration == nil || v.Configuration.Kind != kind ||
		len(v.Configuration.ListIDs) != 1 || v.Configuration.ListIDs[0] != listID ||
		location == nil || location.Level != ViewLocationList || location.ID != listID {
		return fmt.Errorf("%w: identité et configuration de vue standard incohérentes", domain.ErrInvalid)
	}

	return nil
}

// EnsureStandardViews initializes the editable List, Board, and Table views
// once per list. The repository performs each insert atomically by owner and ID.
func (s *Service) EnsureStandardViews(ctx context.Context, owner, listID string) ([]SavedView, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}

	if err := domain.RequireText("listId", listID); err != nil || strings.TrimSpace(listID) != listID {
		return nil, fmt.Errorf("%w: listId invalide", domain.ErrInvalid)
	}

	initializer, ok := s.views.(StandardViewRepository)
	if !ok {
		return nil, fmt.Errorf("%w: initialisation atomique des vues indisponible", domain.ErrInvalid)
	}

	existing, err := s.views.ListViews(ctx, owner, Filter{})
	if err != nil {
		return nil, err
	}

	hasDefault := false

	for _, view := range existing {
		location := view.EffectiveLocation()
		if view.Default && !view.IsArchived() && location != nil &&
			location.Level == ViewLocationList && location.ID == listID {
			hasDefault = true

			break
		}
	}

	standard := []struct {
		kind ViewKind
		name string
	}{
		{kind: ViewList, name: "Liste"},
		{kind: ViewBoard, name: "Board"},
		{kind: ViewTable, name: "Tableau"},
	}

	views := make([]SavedView, 0, len(standard))
	for _, definition := range standard {
		view := s.newStandardView(owner, listID, definition.kind, definition.name, hasDefault)
		if err := view.Validate(); err != nil {
			return nil, err
		}

		ensured, inserted, ensureErr := s.ensureStandardView(ctx, initializer, owner, view)
		if ensureErr != nil {
			return nil, ensureErr
		}

		if inserted && ensured.Default {
			s.releaseDefault(ctx, ensured)
		}

		views = append(views, ensured)
	}

	return views, nil
}

func (s *Service) newStandardView(owner, listID string, kind ViewKind, name string, hasDefault bool) SavedView {
	groupBy := ""
	if kind == ViewList || kind == ViewBoard {
		groupBy = itemStatusField
	}

	now := s.clock.Now().UTC()

	return SavedView{
		ID: StandardViewID(listID, kind), OwnerID: owner,
		Name: name, Domain: followUpListDomain, Density: configurationDensityComfortable,
		Pinned: true, Default: kind == ViewList && !hasDefault,
		Location: &ViewLocation{Level: ViewLocationList, ID: listID},
		Configuration: &ViewConfiguration{
			Kind: kind, ListIDs: []string{listID},
			Columns: []ViewColumn{{Field: itemTitleField}, {Field: itemStatusField}, {Field: itemTypeField}},
			Density: configurationDensityComfortable, GroupBy: groupBy,
		},
		GroupBy: groupBy, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *Service) ensureStandardView(
	ctx context.Context,
	initializer StandardViewRepository,
	owner string,
	view SavedView,
) (SavedView, bool, error) {
	ensured, inserted, err := initializer.EnsureView(ctx, view)
	if err != nil {
		// Another request may have won the unique-index race; read its result.
		ensured, err = s.views.GetView(ctx, owner, view.ID)
	}

	if err != nil {
		return SavedView{}, false, err
	}

	if !ensured.IsArchived() {
		return ensured, inserted, nil
	}

	ensured, err = s.ArchiveView(ctx, owner, ensured.ID, ensured.Version, true)
	if errors.Is(err, domain.ErrConflict) {
		ensured, err = s.views.GetView(ctx, owner, view.ID)
		if err == nil && ensured.IsArchived() {
			err = domain.ErrConflict
		}
	}

	return ensured, inserted, err
}

// releaseDefault keeps a single default view per location. It runs after the
// write so a failure leaves at worst two defaults, never none; clients pick the
// oldest one deterministically.
func (s *Service) releaseDefault(ctx context.Context, kept SavedView) {
	if !kept.Default {
		return
	}

	others, err := s.views.ListViews(ctx, kept.OwnerID, Filter{})
	if err != nil {
		return
	}

	for _, other := range others {
		if other.ID == kept.ID || !other.Default || other.IsArchived() ||
			!sameLocation(other.EffectiveLocation(), kept.EffectiveLocation()) {
			continue
		}

		other.Default = false
		other.Version++
		other.UpdatedAt = s.clock.Now().UTC()
		_ = s.views.UpdateView(ctx, other)
	}
}

func (s *Service) GetView(ctx context.Context, owner, id string) (SavedView, error) {
	return s.views.GetView(ctx, owner, id)
}

func (s *Service) ListViews(ctx context.Context, owner string, f Filter) ([]SavedView, error) {
	return s.views.ListViews(ctx, owner, f)
}

func (s *Service) UpdateView(ctx context.Context, v SavedView) (SavedView, error) {
	v.Density = NormalizeLegacyViewDensity(v.Density)

	cur, err := s.views.GetView(ctx, v.OwnerID, v.ID)
	if err != nil {
		return SavedView{}, err
	}

	if cur.IsArchived() {
		return SavedView{}, domain.ErrArchived
	}

	if cur.Version != v.Version {
		return SavedView{}, domain.ErrConflict
	}

	if cur.Protected && v.Protected {
		return SavedView{}, fmt.Errorf(
			"%w: vue protégée, retirez la protection avant de la modifier", domain.ErrInvalid,
		)
	}

	v.Version++
	v.CreatedAt = cur.CreatedAt

	v.Archive = cur.Archive
	if v.Configuration == nil {
		v.Configuration = cur.Configuration
	}

	if v.Location == nil {
		v.Location = cur.Location
	}

	if err = validateStandardViewIdentity(v); err != nil {
		return SavedView{}, err
	}

	v.UpdatedAt = s.clock.Now().UTC()
	if err = v.Validate(); err != nil {
		return SavedView{}, err
	}

	if err = s.updateView(ctx, v); err != nil {
		return SavedView{}, err
	}

	s.releaseDefault(ctx, v)

	return v, nil
}

func (s *Service) ArchiveView(ctx context.Context, owner, id string, version uint64, restore bool) (SavedView, error) {
	if IsStandardViewID(id) && !restore {
		return SavedView{}, fmt.Errorf("%w: une vue standard ne peut pas être archivée", domain.ErrInvalid)
	}

	v, err := s.views.GetView(ctx, owner, id)
	if err != nil {
		return SavedView{}, err
	}

	if v.Version != version {
		if restore && !v.IsArchived() {
			return v, nil
		}

		return SavedView{}, domain.ErrConflict
	}

	if restore && !v.IsArchived() {
		return v, nil
	}

	if v.Protected && !restore {
		return SavedView{}, fmt.Errorf(
			"%w: vue protégée, retirez la protection avant de la supprimer", domain.ErrInvalid,
		)
	}

	if restore {
		err = v.Restore()
	} else {
		err = v.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return SavedView{}, err
	}

	v.Version++
	v.UpdatedAt = s.clock.Now().UTC()

	return v, s.updateView(ctx, v)
}

func (s *Service) updateView(ctx context.Context, v SavedView) error {
	return s.views.UpdateView(ctx, v)
}

func (s *Service) CreateList(
	ctx context.Context,
	owner, name, description, domainName string,
	order int,
	resources []ResourceRef,
) (FollowUpList, error) {
	v := FollowUpList{
		ID:          uuid.NewV7().String(),
		OwnerID:     owner,
		Name:        strings.TrimSpace(name),
		Description: description,
		Domain:      domainName,
		Order:       order,
		Resources:   resources,
		Version:     1,
		CreatedAt:   s.clock.Now().UTC(),
		UpdatedAt:   s.clock.Now().UTC(),
	}
	if err := v.Validate(); err != nil {
		return FollowUpList{}, err
	}

	return v, s.lists.CreateList(ctx, v)
}

func (s *Service) GetList(ctx context.Context, owner, id string) (FollowUpList, error) {
	return s.lists.GetList(ctx, owner, id)
}

func (s *Service) ListLists(ctx context.Context, owner string, f Filter) ([]FollowUpList, error) {
	return s.lists.ListLists(ctx, owner, f)
}

func (s *Service) UpdateList(ctx context.Context, v FollowUpList) (FollowUpList, error) {
	cur, err := s.lists.GetList(ctx, v.OwnerID, v.ID)
	if err != nil {
		return FollowUpList{}, err
	}

	if cur.IsArchived() {
		return FollowUpList{}, domain.ErrArchived
	}

	if cur.Version != v.Version {
		return FollowUpList{}, domain.ErrConflict
	}

	v.Version++
	v.CreatedAt = cur.CreatedAt
	v.Archive = cur.Archive

	v.UpdatedAt = s.clock.Now().UTC()
	if err = v.Validate(); err != nil {
		return FollowUpList{}, err
	}

	return v, s.updateList(ctx, v)
}

func (s *Service) ArchiveList(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (FollowUpList, error) {
	v, err := s.lists.GetList(ctx, owner, id)
	if err != nil {
		return FollowUpList{}, err
	}

	if v.Version != version {
		return FollowUpList{}, domain.ErrConflict
	}

	if restore {
		err = v.Restore()
	} else {
		err = v.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return FollowUpList{}, err
	}

	v.Version++
	v.UpdatedAt = s.clock.Now().UTC()

	return v, s.updateList(ctx, v)
}

func (s *Service) updateList(ctx context.Context, v FollowUpList) error {
	return s.lists.UpdateList(ctx, v)
}
