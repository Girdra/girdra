package productivity

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// ListVisibility controls who can see an organizational list. Sharing is
// explicit: a private list is never returned to another owner.
type ListVisibility string

const (
	VisibilityPrivate ListVisibility = "private"
	VisibilityShared  ListVisibility = "shared"
)

type ItemOpenMode string

const (
	ItemOpenPanel      ItemOpenMode = "panel"
	ItemOpenModal      ItemOpenMode = "modal"
	ItemOpenFullscreen ItemOpenMode = "fullscreen"
)

func NormalizeItemOpenMode(mode ItemOpenMode) ItemOpenMode {
	if mode == "" {
		return ItemOpenPanel
	}

	return mode
}

func validItemOpenMode(mode ItemOpenMode) bool {
	return mode == "" || mode == ItemOpenPanel || mode == ItemOpenModal || mode == ItemOpenFullscreen
}

type FieldType string

const (
	FieldText        FieldType = "text"
	FieldNumber      FieldType = "number"
	FieldAmount      FieldType = "amount"
	FieldDate        FieldType = "date"
	FieldCheckbox    FieldType = "checkbox"
	FieldSelect      FieldType = "select"
	FieldMultiSelect FieldType = "multi-select"
	FieldTags        FieldType = "tags"
	FieldRelation    FieldType = "relation"
	FieldPullRequest FieldType = "pull-request"
)

const (
	defaultPriorityName        = "Priority"
	standardPriorityProvenance = "standard:priority"
)

// defaultPriorityOptions go from the most to the least urgent: the rank carries
// the level, never the label. Items store the label: changing one here requires
// a migration that first writes the previous options on the existing lists.
var defaultPriorityOptions = []string{"Urgent", "High", "Normal", "Low"}

type CustomValue struct {
	Type     FieldType      `json:"type"`
	Text     string         `json:"text,omitempty"`
	Number   *float64       `json:"number,omitempty"`
	Amount   *int64         `json:"amount,omitempty"`
	Date     *time.Time     `json:"date,omitempty"`
	Checkbox *bool          `json:"checkbox,omitempty"`
	Option   string         `json:"option,omitempty"`
	Options  []string       `json:"options,omitempty"`
	Relation *RelationValue `json:"relation,omitempty"`
}

type OrganizationList struct {
	ID      string
	OwnerID string
	// ItemPrefix numbers the new items. Empty means the default of the instance.
	ItemPrefix    string
	ItemPrefixSet bool `json:"-"`
	// Slug is the optional readable address segment of the list, unique among
	// the lists of its folder (or of its space when it has no folder).
	Slug                    string
	SlugSet                 bool `json:"-"`
	Name                    string
	Description             string
	Domain                  string
	Icon                    string
	Color                   string
	Visibility              ListVisibility
	SharedWith              []string
	TagOptions              []string `json:"-"`
	StandardPriorityDefault string   `json:"-"`
	// PriorityName is the label of the standard priority field. Empty means
	// defaultPriorityName.
	PriorityName string `json:"-"`
	// PriorityOptions are the priority labels of the list, from the most to the
	// least urgent. Empty means defaultPriorityOptions.
	PriorityOptions     []string `json:"-"`
	StandardTagsDefault []string `json:"-"`
	Commands            []ListCommand
	// Statuses are the workflow columns of the list. Empty means "defaults": the
	// read side then offers DefaultStatuses, and nothing is stored until the user edits them.
	Statuses   []ListStatus
	StatusSets []StatusSet
	// StatusMapping is supplied only while applying a status workflow change. It
	// is never persisted with the list itself.
	StatusMapping map[string]string `json:"-"`
	// SpaceID, FolderID and Order place the list in the hierarchy. They are
	// optional so lists written before the hierarchy existed stay readable.
	SpaceID      string
	FolderID     string
	Order        int
	MaxItemDepth int

	MaxItemDepthSet bool `json:"-"`
	ItemOpenMode    ItemOpenMode

	// PullRequestClosingStatusID overrides the default done/closed status used
	// when a merged Pull Request contains a closing reference to a Girdra item.
	PullRequestClosingStatusID  string
	PullRequestClosingStatusSet bool `json:"-"`

	Provenance string
	Capability ListCapability
	Version    uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListCapability distinguishes source projections from managed lists.
type ListCapability string

const (
	ListCapabilityManaged   ListCapability = "managed"
	ListCapabilityProjected ListCapability = "projected"
)

func canonicalListID(id string) string {
	for _, alias := range canonicalSystemListAliases {
		if alias.CanonicalID == id {
			return id
		}
	}

	return ""
}

// ListCommand is an allow-listed action exposed by a list in the command palette.
type ListCommand struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	TargetID string `json:"targetId,omitempty"`
	ItemType string `json:"itemType,omitempty"`
	Shortcut string `json:"shortcut,omitempty"`
	Archived bool   `json:"archived,omitempty"`
}

var listCommandShortcutPattern = regexp.MustCompile(`^(?:(?:ctrl|meta|alt|shift)\+)*[a-z0-9]$`)

type Item struct {
	ID              string
	PublicID        string
	ItemPrefix      string
	ListID          string
	OwnerID         string
	Type            string
	Title           string
	Description     string
	Status          string
	Order           int
	ParentID        string `json:"parentId,omitempty"`
	ParentType      string `json:"parentType,omitempty"`
	Depth           int    `json:"depth"`
	IsParent        bool   `json:"isParent"`
	DueAt           *time.Time
	CompletedAt     *time.Time
	StatusChangedAt time.Time
	Owner           string
	// Assignees are the household members the item is assigned to, by member
	// ID; OwnerAssignee names the owner, who has no member document.
	Assignees            []string        `json:"assignees,omitempty"`
	Resource             *ResourceRef    `json:"sourceRef,omitempty"`
	Source               *ResolvedSource `json:"source,omitempty"`
	Fields               map[string]CustomValue
	ShowPullRequestBadge bool `json:"showPullRequestBadge"`
	// Checklists are an item component; nil on update keeps the stored ones.
	Checklists []Checklist `json:"checklists,omitempty"`
	Provenance string
	// IdempotencyKey is a persistence-only request replay guard; it is never exposed in item JSON.
	IdempotencyKey string `json:"-"`
	// IdempotencyFingerprint binds an idempotency key to its immutable create intent.
	IdempotencyFingerprint string `json:"-"`
	Version                uint64
	// GitHubIssueSourceVersion is an internal monotonic snapshot guard for
	// provider-owned projections. It is deliberately omitted from API JSON.
	GitHubIssueSourceVersion uint64 `json:"-"`
	// GitHubIssueProjectedStatus records which repository mapping was applied
	// for that source version, so retries do not repeat recurrence transitions.
	GitHubIssueProjectedStatus string `json:"-"`
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ItemVersion identifies an item revision in a bulk update.
type ItemVersion struct {
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	Order   *int   `json:"order,omitempty"`
}

// ItemBulkChanges contains the fields that a bulk edit can apply uniformly.
// DueAtSet distinguishes an omitted date from an explicit clear.
type ItemBulkChanges struct {
	Type        *string
	Title       *string
	Description *string
	Status      *string
	Owner       *string
	DueAt       *time.Time
	DueAtSet    bool
	Fields      map[string]*CustomValue
}

// ItemBulkUpdateResult keeps the prior value for derived transitions such as
// recurrence completion and due-date synchronization.
type ItemBulkUpdateResult struct {
	Before  Item
	Updated Item
}

// ResolvedSource is a read-only projection of the current business aggregate.
// It is never persisted with the organization item.
type ResolvedSource struct {
	Available   bool                   `json:"available"`
	Archived    bool                   `json:"archived,omitempty"`
	Title       string                 `json:"title,omitempty"`
	Status      string                 `json:"status,omitempty"`
	StatusGroup StatusGroup            `json:"statusGroup,omitempty"`
	Amount      *int64                 `json:"amountCents,omitempty"`
	Date        *time.Time             `json:"date,omitempty"`
	CompletedAt *time.Time             `json:"completedAt,omitempty"`
	ItemID      string                 `json:"itemId,omitempty"`
	ListID      string                 `json:"listId,omitempty"`
	ReadOnly    bool                   `json:"readOnly,omitempty"`
	Fields      map[string]CustomValue `json:"fields,omitempty"`
	Version     uint64                 `json:"version,omitempty"`
}

// SourceResolver reads business aggregates without making productivity their
// source of truth. Implementations belong to infrastructure.
type SourceResolver interface {
	ResolveSource(context.Context, string, ResourceRef) (ResolvedSource, error)
}

// BatchSourceResolver optionally resolves several resources in one read-model
// pass. Results preserve the input order; implementations must keep the same
// owner and availability semantics as ResolveSource.
type BatchSourceResolver interface {
	ResolveSources(context.Context, string, []ResourceRef) ([]ResolvedSource, error)
}

type FieldDefinition struct {
	ID         string
	ListID     string
	OwnerID    string
	Name       string
	Type       FieldType
	Order      int
	Default    *CustomValue
	Validation map[string]string
	Options    []string
	Provenance string
	Version    uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

type OrganizationFilter struct {
	Archived *bool
	// IncludePending keeps the requests of the portal that wait for moderation,
	// which every other listing leaves out.
	IncludePending bool
	Domain         string
	HasParent      *bool
	IsParent       *bool
	ParentID       string
	ParentType     string
	Depth          *int
	DescendantsOf  string
}

type StatusAgeItemPage struct {
	Items      []Item
	NextCursor string
	HasMore    bool
}

// StatusAgeItemRepository returns only active items whose status timestamp is
// at or before the cutoff, ordered by status timestamp then ID for stable paging.
type StatusAgeItemRepository interface {
	ListStatusAgeItems(
		context.Context,
		string,
		string,
		string,
		time.Time,
		string,
		int,
	) (StatusAgeItemPage, error)
}

type OrganizationRepository interface {
	CreateOrganizationList(context.Context, OrganizationList) error
	GetOrganizationList(context.Context, string, string) (OrganizationList, error)
	ListOrganizationLists(context.Context, string, OrganizationFilter) ([]OrganizationList, error)
	UpdateOrganizationList(context.Context, OrganizationList) error
	NextItemPublicID(context.Context, string) (string, error)
	CreateItem(context.Context, Item) error
	GetItem(context.Context, string, string) (Item, error)
	GetItemsByIDs(context.Context, string, []string) ([]Item, error)
	ListItems(context.Context, string, string, OrganizationFilter) ([]Item, error)
	UpdateItem(context.Context, Item) error
	BulkUpdateItems(context.Context, []Item) error
	CreateFieldDefinition(context.Context, FieldDefinition) error
	GetFieldDefinition(context.Context, string, string) (FieldDefinition, error)
	ListFieldDefinitions(context.Context, string, string, OrganizationFilter) ([]FieldDefinition, error)
	UpdateFieldDefinition(context.Context, FieldDefinition) error
}

// ItemPrefixRepository owns the persistent prefix namespace and its counters.
type ItemPrefixRepository interface {
	ListItemPrefixes(context.Context, string) ([]string, error)
	CreateItemPrefix(context.Context, string, string) error
	HasItemPrefix(context.Context, string, string) (bool, error)
	NextItemPublicIDForPrefix(context.Context, string, string) (string, error)
}

func (s *OrganizationService) ListItemPrefixes(ctx context.Context, owner string) ([]string, error) {
	repo, ok := s.repository.(ItemPrefixRepository)
	if !ok {
		return []string{DefaultItemPrefix}, nil
	}

	return repo.ListItemPrefixes(ctx, owner)
}

func (s *OrganizationService) CreateItemPrefix(ctx context.Context, owner, prefix string) error {
	if err := ValidateItemPrefix(prefix); err != nil {
		return err
	}

	repo, ok := s.repository.(ItemPrefixRepository)
	if !ok {
		return domain.ErrInvalid
	}

	return repo.CreateItemPrefix(ctx, owner, prefix)
}

func (s *OrganizationService) validateItemPrefix(ctx context.Context, owner, prefix string) error {
	if err := ValidateItemPrefix(prefix); err != nil {
		return err
	}

	repo, ok := s.repository.(ItemPrefixRepository)
	if !ok {
		if prefix == DefaultItemPrefix {
			return nil
		}

		return domain.ErrInvalid
	}

	exists, err := repo.HasItemPrefix(ctx, owner, prefix)
	if err != nil {
		return err
	}

	if !exists {
		return message.PrefixMissing.As(domain.ErrInvalid)
	}

	return nil
}

// RelationChoiceItemRepository searches titles without resolving full lists.
type RelationChoiceItemRepository interface {
	SearchRelationChoiceItems(context.Context, string, string, int) ([]Item, error)
}

// OrganizationItemIdempotencyRepository atomically enforces request-key
// uniqueness for item creation.
type OrganizationItemIdempotencyRepository interface {
	GetItemByIdempotencyKey(context.Context, string, string, string) (Item, error)
}

type OrganizationService struct {
	repository OrganizationRepository
	hierarchy  HierarchyRepository
	resolver   SourceResolver
	clock      domain.Clock
	// dependencies is optional: without an Inbox adapter, completing a blocker
	// only updates the projections.
	dependencies  ItemDependencyNotifier
	assignees     ItemAssignees
	mentions      CommentMentionsNotifier
	statusChanges ItemStatusChangeNotifier
	intakeGuard   PortalIntakeGuard
}

func NewOrganizationService(
	repository OrganizationRepository,
	clock domain.Clock,
	resolvers ...SourceResolver,
) *OrganizationService {
	s := &OrganizationService{repository: repository, clock: clock}
	// The Mongo adapter implements both ports; lightweight fakes may not.
	s.hierarchy, _ = repository.(HierarchyRepository)
	if len(resolvers) > 0 {
		s.resolver = resolvers[0]
	}

	return s
}

// ItemStatusChangeNotifier applies cross-resource business effects after an
// item status has been updated through the canonical organization service.
type ItemStatusChangeNotifier interface {
	StatusChanged(context.Context, Item, Item) (Item, bool, error)
}

func (s *OrganizationService) SetStatusChangeNotifier(notifier ItemStatusChangeNotifier) {
	s.statusChanges = notifier
}

func (l OrganizationList) Validate() error {
	if err := validateOwner(l.OwnerID); err != nil {
		return err
	}

	if l.ItemPrefix != "" {
		if err := ValidateItemPrefix(l.ItemPrefix); err != nil {
			return err
		}
	}

	if mode := NormalizeItemOpenMode(l.ItemOpenMode); !validItemOpenMode(mode) {
		return message.OpenModeInvalid.As(domain.ErrInvalid)
	}

	if err := ValidateSlug(l.Slug); err != nil {
		return err
	}

	if l.PullRequestClosingStatusID != "" {
		found := false

		for _, status := range l.EffectiveStatuses() {
			if status.ID == l.PullRequestClosingStatusID {
				found = true

				break
			}
		}

		if !found {
			return message.ClosingStatusInvalid.As(domain.ErrInvalid)
		}
	}

	if err := domain.RequireText("name", l.Name); err != nil {
		return err
	}

	if !validDomain(l.Domain) {
		return fmt.Errorf("%w: invalid domain", domain.ErrInvalid)
	}

	if l.Version == 0 {
		return message.VersionInvalid.As(domain.ErrInvalid)
	}

	if l.Visibility != VisibilityPrivate && l.Visibility != VisibilityShared {
		return message.VisibilityInvalid.As(domain.ErrInvalid)
	}

	if l.Visibility == VisibilityShared && len(l.SharedWith) == 0 {
		return message.ShareIncomplete.As(domain.ErrInvalid)
	}

	if l.FolderID != "" && l.SpaceID == "" {
		return message.SpaceRequired.As(domain.ErrInvalid)
	}

	if l.Order < 0 || l.Order > maxHierarchyOrder {
		return message.OrderInvalid.As(domain.ErrInvalid)
	}

	if l.MaxItemDepth < 0 || l.MaxItemDepth > maxItemHierarchyDepth {
		return message.DepthInvalid.As(domain.ErrInvalid)
	}

	if err := validateListStatuses(l.Statuses); err != nil {
		return err
	}

	return validateListCommands(l.Commands)
}

func validateListCommands(commands []ListCommand) error {
	seen, shortcuts := map[string]bool{}, map[string]bool{}
	for _, command := range commands {
		if strings.TrimSpace(command.ID) == "" || strings.TrimSpace(command.Label) == "" || seen[command.ID] {
			return message.CommandInvalid.As(domain.ErrInvalid)
		}

		seen[command.ID] = true
		switch command.Kind {
		case "open-list", "create-item", "apply-view", "open-dashboard":
		default:
			return message.CommandTypeRefused.As(domain.ErrInvalid)
		}

		if command.Kind == "create-item" && strings.TrimSpace(command.ItemType) == "" {
			return message.CommandTypeRequired.As(domain.ErrInvalid)
		}

		if (command.Kind == "apply-view" || command.Kind == "open-dashboard") &&
			strings.TrimSpace(command.TargetID) == "" {
			return message.CommandTargetRequired.As(domain.ErrInvalid)
		}

		key := normalizeListCommandShortcut(command.Shortcut)
		if key != "" {
			if !listCommandShortcutPattern.MatchString(key) ||
				key == "ctrl+k" || key == "meta+k" || key == "escape" || key == "?" {
				return message.ShortcutInvalid.As(domain.ErrInvalid)
			}

			if !command.Archived && shortcuts[key] {
				return message.ShortcutTaken.As(domain.ErrInvalid)
			}

			if !command.Archived {
				shortcuts[key] = true
			}
		}
	}

	return nil
}

func normalizeListCommandShortcut(value string) string {
	key := strings.ToLower(strings.Join(strings.Fields(value), ""))
	key = strings.ReplaceAll(key, "maj+", "shift+")
	key = strings.ReplaceAll(key, "contrôle+", "ctrl+")
	key = strings.ReplaceAll(key, "commande+", "meta+")

	return key
}

func (i Item) Validate() error {
	if err := validateOwner(i.OwnerID); err != nil {
		return err
	}

	if err := validateAssignees(i.Assignees); err != nil {
		return err
	}

	if strings.TrimSpace(i.ListID) == "" {
		return message.ListRequired.As(domain.ErrInvalid)
	}

	if err := domain.RequireText("title", i.Title); err != nil {
		return err
	}

	if strings.TrimSpace(i.Type) == "" {
		return message.ItemTypeRequired.As(domain.ErrInvalid)
	}

	if i.Version == 0 {
		return message.VersionInvalid.As(domain.ErrInvalid)
	}

	if i.IdempotencyKey != "" &&
		(strings.TrimSpace(i.IdempotencyKey) != i.IdempotencyKey || len(i.IdempotencyKey) > 200) {
		return fmt.Errorf("%w: invalid idempotency key", domain.ErrInvalid)
	}

	if i.ParentID == i.ID && i.ParentID != "" {
		return message.ParentIsSelf.As(domain.ErrInvalid)
	}

	if i.Resource != nil && (!validDomain(i.Resource.Domain) || strings.TrimSpace(i.Resource.ID) == "" ||
		strings.TrimSpace(i.Resource.Domain) != i.Resource.Domain ||
		strings.TrimSpace(i.Resource.ID) != i.Resource.ID) {
		return fmt.Errorf("%w: invalid resource", domain.ErrInvalid)
	}

	for _, value := range i.Fields {
		if err := validateCustomValue(value); err != nil {
			return err
		}
	}

	return nil
}

func (f FieldDefinition) Validate() error {
	if err := validateOwner(f.OwnerID); err != nil {
		return err
	}

	if strings.TrimSpace(f.ListID) == "" || strings.TrimSpace(f.Name) == "" {
		return message.FieldDefinitionIncomplete.As(domain.ErrInvalid)
	}

	switch f.Type {
	case FieldText,
		FieldNumber,
		FieldAmount,
		FieldDate,
		FieldCheckbox,
		FieldSelect,
		FieldMultiSelect,
		FieldTags,
		FieldRelation,
		FieldPullRequest:
	default:
		return message.FieldTypeInvalid.As(domain.ErrInvalid)
	}

	if f.Version == 0 {
		return message.VersionInvalid.As(domain.ErrInvalid)
	}

	if f.Default != nil {
		if err := validateFieldValue(f, *f.Default); err != nil {
			return err
		}
	}

	if (f.Type == FieldSelect || f.Type == FieldMultiSelect) && len(f.Options) == 0 {
		return message.FieldOptionsRequired.As(domain.ErrInvalid)
	}

	if f.Type == FieldTags {
		seen := make(map[string]struct{}, len(f.Options))
		for _, tag := range f.Options {
			if strings.TrimSpace(tag) == "" || tag != strings.TrimSpace(tag) {
				return message.TagNameInvalid.As(domain.ErrInvalid)
			}

			if _, exists := seen[tag]; exists {
				return message.TagDuplicate.As(domain.ErrInvalid)
			}

			seen[tag] = struct{}{}
		}
	}

	return nil
}

func validateCustomValue(value CustomValue) error {
	if value.Relation == nil {
		return nil
	}

	relation := value.Relation
	if value.Type != FieldRelation || !validDomain(relation.Domain) ||
		strings.TrimSpace(relation.ID) == "" ||
		strings.TrimSpace(relation.Domain) != relation.Domain ||
		strings.TrimSpace(relation.ID) != relation.ID {
		return message.FieldRelationInvalid.As(domain.ErrInvalid)
	}

	return nil
}

func validateFieldValue(field FieldDefinition, value CustomValue) error {
	if value.Type != field.Type {
		return message.FieldValueTypeInvalid.As(domain.ErrInvalid)
	}

	switch field.Type {
	case FieldNumber:
		if value.Number == nil || math.IsNaN(*value.Number) || math.IsInf(*value.Number, 0) {
			return message.NumberInvalid.As(domain.ErrInvalid)
		}
	case FieldAmount:
		if value.Amount == nil {
			return message.AmountInvalid.As(domain.ErrInvalid)
		}
	case FieldDate:
		if value.Date == nil {
			return message.DateInvalid.As(domain.ErrInvalid)
		}
	case FieldCheckbox:
		if value.Checkbox == nil {
			return message.FieldValueTypeInvalid.As(domain.ErrInvalid)
		}
	case FieldSelect:
		if !containsFieldOption(field.Options, value.Option) {
			return message.OptionInvalid.As(domain.ErrInvalid)
		}
	case FieldMultiSelect:
		if len(value.Options) == 0 {
			return message.OptionInvalid.As(domain.ErrInvalid)
		}

		seen := make(map[string]struct{}, len(value.Options))
		for _, option := range value.Options {
			if !containsFieldOption(field.Options, option) {
				return message.OptionInvalid.As(domain.ErrInvalid)
			}

			if _, exists := seen[option]; exists {
				return message.OptionDuplicate.As(domain.ErrInvalid)
			}

			seen[option] = struct{}{}
		}
	case FieldTags:
		return validateTagValues(field.Options, value.Options)
	case FieldRelation:
		if value.Relation == nil {
			return message.FieldRelationMissing.As(domain.ErrInvalid)
		}

		return validateCustomValue(value)
	}

	return nil
}

func validateTagValues(allowed, selected []string) error {
	seen := make(map[string]struct{}, len(selected))
	for _, tag := range selected {
		if !containsFieldOption(allowed, tag) {
			return message.TagInvalid.As(domain.ErrInvalid)
		}

		if _, exists := seen[tag]; exists {
			return message.TagDuplicate.As(domain.ErrInvalid)
		}

		seen[tag] = struct{}{}
	}

	return nil
}

func containsFieldOption(options []string, wanted string) bool {
	for _, option := range options {
		if option == wanted {
			return true
		}
	}

	return false
}

func (s *OrganizationService) CreateList(
	ctx context.Context,
	owner string,
	list OrganizationList,
) (OrganizationList, error) {
	list.ID, list.OwnerID, list.Version = uuid.NewV7().String(), owner, 1
	now := s.clock.Now().UTC()

	list.CreatedAt, list.UpdatedAt = now, now
	if list.Capability == "" {
		list.Capability = ListCapabilityManaged
	}

	if list.Visibility == "" {
		list.Visibility = VisibilityPrivate
	}

	if list.Domain == "" {
		list.Domain = "follow_up_list"
	}

	list.Statuses = normalizeStatuses(list.Statuses)

	if err := s.applyListDefaults(ctx, &list); err != nil {
		return OrganizationList{}, err
	}

	if err := s.validateItemPrefix(ctx, owner, list.ItemPrefix); err != nil {
		return OrganizationList{}, err
	}

	placed, folder, err := s.resolvePlacement(ctx, owner, list.SpaceID, list.FolderID)
	if err != nil {
		return OrganizationList{}, err
	}

	list.SpaceID, list.FolderID = placed, folder
	list.Slug, list.SlugSet = NormalizeSlug(list.Slug), false

	if err = list.Validate(); err != nil {
		return OrganizationList{}, err
	}

	if err = s.requireFreeListSlug(ctx, list); err != nil {
		return OrganizationList{}, err
	}

	if err = s.validateCommandShortcuts(ctx, owner, list.ID, list.Commands); err != nil {
		return OrganizationList{}, err
	}

	return list, s.repository.CreateOrganizationList(ctx, list)
}

func (s *OrganizationService) GetList(ctx context.Context, owner, id string) (OrganizationList, error) {
	return s.repository.GetOrganizationList(ctx, owner, id)
}

func (s *OrganizationService) ListLists(
	ctx context.Context,
	owner string,
	f OrganizationFilter,
) ([]OrganizationList, error) {
	return s.repository.ListOrganizationLists(ctx, owner, f)
}

func (s *OrganizationService) prepareListPrefix(ctx context.Context, list, current *OrganizationList) error {
	if !list.ItemPrefixSet {
		list.ItemPrefix = current.ItemPrefix
	}

	list.ItemPrefixSet = false

	if list.ItemPrefix == "" {
		defaults, err := s.listDefaults(ctx)
		if err != nil {
			return err
		}

		list.ItemPrefix = defaults.ItemPrefix
	}

	return s.validateItemPrefix(ctx, list.OwnerID, list.ItemPrefix)
}

func (s *OrganizationService) UpdateList(ctx context.Context, list OrganizationList) (OrganizationList, error) {
	cur, err := s.repository.GetOrganizationList(ctx, list.OwnerID, list.ID)
	if err != nil {
		return OrganizationList{}, err
	}

	if cur.IsArchived() {
		return OrganizationList{}, domain.ErrArchived
	}

	if cur.Version != list.Version {
		return OrganizationList{}, domain.ErrConflict
	}

	list.Version++

	list.CreatedAt, list.Archive = cur.CreatedAt, cur.Archive
	list.TagOptions = cur.TagOptions
	list.PriorityName, list.PriorityOptions = cur.PriorityName, cur.PriorityOptions
	list.StandardPriorityDefault, list.StandardTagsDefault = cur.StandardPriorityDefault, cur.StandardTagsDefault

	list.Capability, list.Provenance = cur.Capability, cur.Provenance
	if err := s.prepareListPrefix(ctx, &list, &cur); err != nil {
		return OrganizationList{}, err
	}

	if list.ItemOpenMode == "" {
		list.ItemOpenMode = cur.ItemOpenMode
	}

	if !list.PullRequestClosingStatusSet {
		list.PullRequestClosingStatusID = cur.PullRequestClosingStatusID
	}

	list.PullRequestClosingStatusSet = false
	if !list.MaxItemDepthSet {
		list.MaxItemDepth = cur.MaxItemDepth
	}

	list.MaxItemDepthSet = false
	// The place of a list changes only through MoveList, so a plain edit
	// (rename, icon, commands) cannot detach it from its folder by omission.
	list.SpaceID, list.FolderID, list.Order = cur.SpaceID, cur.FolderID, cur.Order

	if list.SlugSet {
		list.Slug = NormalizeSlug(list.Slug)
	} else {
		list.Slug = cur.Slug
	}

	list.SlugSet = false

	if strings.HasPrefix(cur.ID, "system:") || canonicalListID(cur.ID) != "" {
		list.Domain = cur.Domain
	}

	if list.Commands == nil {
		list.Commands = cur.Commands
	}

	commandsChanged := !reflect.DeepEqual(list.Commands, cur.Commands)

	if list.StatusSets == nil {
		list.StatusSets = cur.StatusSets
	}

	var renamed map[string]string

	if list.Statuses == nil {
		list.Statuses = cur.Statuses
	} else {
		list.Statuses = normalizeStatuses(list.Statuses)

		renamed = renamedStatuses(cur.EffectiveStatuses(), list.Statuses)
		for old, name := range list.StatusMapping {
			if strings.TrimSpace(old) != "" && strings.TrimSpace(name) != "" {
				renamed[old] = name
			}
		}
	}

	list.UpdatedAt = s.clock.Now().UTC()
	if err := list.Validate(); err != nil {
		return OrganizationList{}, err
	}

	if err := s.checkPendingStatusKept(ctx, cur, list); err != nil {
		return OrganizationList{}, err
	}

	if commandsChanged {
		if err := s.validateCommandShortcuts(ctx, list.OwnerID, list.ID, list.Commands); err != nil {
			return OrganizationList{}, err
		}
	}

	if list.Slug != cur.Slug {
		if err := s.requireFreeListSlug(ctx, list); err != nil {
			return OrganizationList{}, err
		}
	}

	if err := s.repository.UpdateOrganizationList(ctx, list); err != nil {
		return OrganizationList{}, err
	}

	return list, s.renameItemStatuses(ctx, list.OwnerID, list.ID, renamed)
}

func (s *OrganizationService) validateCommandShortcuts(
	ctx context.Context,
	owner, currentListID string,
	commands []ListCommand,
) error {
	shortcuts := map[string]struct{}{}

	for _, command := range commands {
		if !command.Archived && command.Shortcut != "" {
			shortcuts[normalizeListCommandShortcut(command.Shortcut)] = struct{}{}
		}
	}

	if len(shortcuts) == 0 {
		return nil
	}

	active := false

	lists, err := s.repository.ListOrganizationLists(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return err
	}

	for _, list := range lists {
		if list.ID == currentListID {
			continue
		}

		for _, command := range list.Commands {
			if command.Archived || command.Shortcut == "" {
				continue
			}

			if _, exists := shortcuts[normalizeListCommandShortcut(command.Shortcut)]; exists {
				return message.ShortcutTakenElsewhere.As(domain.ErrInvalid)
			}
		}
	}

	return nil
}

func (s *OrganizationService) ArchiveList(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (OrganizationList, error) {
	list, err := s.repository.GetOrganizationList(ctx, owner, id)
	if err != nil {
		return OrganizationList{}, err
	}

	if list.Version != version {
		return OrganizationList{}, domain.ErrConflict
	}

	if restore {
		err = list.Restore()
	} else {
		err = list.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return OrganizationList{}, err
	}

	list.Version++
	list.UpdatedAt = s.clock.Now().UTC()

	return list, s.repository.UpdateOrganizationList(ctx, list)
}

// nextItemPublicID allocates a number with the requested prefix, else with the
// one of the list, else with the default of the instance.
func (s *OrganizationService) nextItemPublicID(
	ctx context.Context,
	owner string,
	list OrganizationList,
	prefix string,
) (string, error) {
	if prefix == "" {
		prefix = list.ItemPrefix
	}

	if prefix == "" {
		defaults, err := s.listDefaults(ctx)
		if err != nil {
			return "", err
		}

		prefix = defaults.ItemPrefix
	}

	if err := s.validateItemPrefix(ctx, owner, prefix); err != nil {
		return "", err
	}

	if repo, ok := s.repository.(ItemPrefixRepository); ok {
		return repo.NextItemPublicIDForPrefix(ctx, owner, prefix)
	}

	return s.repository.NextItemPublicID(ctx, owner)
}

func (s *OrganizationService) CreateItem(ctx context.Context, owner, listID string, item Item) (Item, error) {
	return s.createItem(ctx, owner, listID, item, false)
}

// ImportedItemRepository stores an imported item and reserves its public ID
// atomically. It is not a general-purpose route for choosing an item number.
type ImportedItemRepository interface {
	CreateImportedItem(context.Context, Item) error
}

// CreateImportedItem validates an item with an existing public ID. The caller
// must authorize the import and resolve list, parent and member references first.
func (s *OrganizationService) CreateImportedItem(
	ctx context.Context,
	owner, listID string,
	item Item,
) (Item, error) {
	return s.createItem(ctx, owner, listID, item, true)
}

func setCreatedItemDates(item *Item, now time.Time, imported bool) {
	if !imported || item.StatusChangedAt.IsZero() {
		item.StatusChangedAt = now
	} else {
		item.StatusChangedAt = item.StatusChangedAt.UTC()
	}

	if !imported || item.CreatedAt.IsZero() {
		item.CreatedAt = now
	} else {
		item.CreatedAt = item.CreatedAt.UTC()
	}

	if !imported || item.UpdatedAt.IsZero() {
		item.UpdatedAt = now
	} else {
		item.UpdatedAt = item.UpdatedAt.UTC()
	}
}

func (s *OrganizationService) setCreatedItemPublicID(
	ctx context.Context,
	owner string,
	list OrganizationList,
	item *Item,
	imported bool,
) error {
	if imported {
		_, _, err := ParseItemPublicID(item.PublicID)

		return err
	}

	id, err := s.nextItemPublicID(ctx, owner, list, item.ItemPrefix)
	item.PublicID = id

	return err
}

func (s *OrganizationService) storeCreatedItem(ctx context.Context, item Item, imported bool) error {
	if imported {
		repository, ok := s.repository.(ImportedItemRepository)
		if !ok {
			return fmt.Errorf("%w: item import is unavailable", domain.ErrInvalid)
		}

		return repository.CreateImportedItem(ctx, item)
	}

	if err := s.repository.CreateItem(ctx, item); err != nil {
		return err
	}

	s.announceAssignees(ctx, item, nil)

	return nil
}

func (s *OrganizationService) createItem(
	ctx context.Context,
	owner, listID string,
	item Item,
	imported bool,
) (Item, error) {
	item.ID, item.OwnerID, item.ListID, item.Version = uuid.NewV7().String(), owner, listID, 1

	now := s.clock.Now().UTC()
	setCreatedItemDates(&item, now, imported)

	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return Item{}, err
	}

	if list.Capability == ListCapabilityProjected {
		return Item{}, message.ListReadOnly.As(domain.ErrInvalid)
	}

	if item.Resource != nil && item.Resource.Domain != list.Domain {
		return Item{}, fmt.Errorf("%w: the domain of the reference differs from the list", domain.ErrInvalid)
	}

	// Validate before allocating a public identifier.
	if item.Resource == nil {
		if statuses := list.EffectiveStatuses(); item.Status == "" && len(statuses) > 0 {
			item.Status = statuses[0].Name
		}

		if err = validateItemStatus(list, item.Status); err != nil {
			return Item{}, err
		}
	}

	if err = s.setCreatedItemPublicID(ctx, owner, list, &item, imported); err != nil {
		return Item{}, err
	}

	if item.Order == 0 {
		if item.Order, err = s.nextItemOrder(ctx, owner, listID); err != nil {
			return Item{}, err
		}
	}

	item.Fields, err = s.normalizeItemFields(ctx, owner, listID, item.Fields, true)
	if err != nil {
		return Item{}, err
	}

	if item.Checklists, err = NormalizeChecklists(item.Checklists); err != nil {
		return Item{}, err
	}

	if err = item.Validate(); err != nil {
		return Item{}, err
	}

	if item.ParentID != "" {
		if err = s.validateItemParent(ctx, owner, listID, item.ID, item.ParentID); err != nil {
			return Item{}, err
		}
	}

	if err = s.checkAssignees(ctx, item, nil); err != nil {
		return Item{}, err
	}

	if err = s.storeCreatedItem(ctx, item, imported); err != nil {
		return Item{}, err
	}

	return item, nil
}

func (s *OrganizationService) GetItem(ctx context.Context, owner, id string) (Item, error) {
	item, err := s.repository.GetItem(ctx, owner, id)
	if err != nil {
		return Item{}, err
	}

	items, err := s.ListItems(ctx, owner, item.ListID, OrganizationFilter{})
	if err != nil {
		return Item{}, err
	}

	for _, candidate := range items {
		if candidate.ID == id {
			return candidate, nil
		}
	}

	return Item{}, domain.ErrNotFound
}

func (s *OrganizationService) GetItemByIdempotencyKey(
	ctx context.Context,
	owner, listID, key string,
) (Item, error) {
	repository, ok := s.repository.(OrganizationItemIdempotencyRepository)
	if !ok {
		return Item{}, fmt.Errorf("%w: idempotency repository unavailable", domain.ErrInvalid)
	}

	item, err := repository.GetItemByIdempotencyKey(ctx, owner, listID, key)
	if err != nil {
		return Item{}, err
	}

	return s.GetItem(ctx, owner, item.ID)
}

// ItemPublicIDRepository finds an item by its public identifier (TASK-12).
// The Mongo adapter implements it; lightweight fakes may not.
type ItemPublicIDRepository interface {
	GetItemByPublicID(context.Context, string, string) (Item, error)
}

// GetItemByPublicID reads an item from its public identifier (TASK-12),
// case-insensitively, with the same projection as GetItem.
func (s *OrganizationService) GetItemByPublicID(ctx context.Context, owner, publicID string) (Item, error) {
	repository, ok := s.repository.(ItemPublicIDRepository)

	publicID = NormalizeItemPublicID(publicID)
	if !ok || publicID == "" {
		return Item{}, domain.ErrNotFound
	}

	item, err := repository.GetItemByPublicID(ctx, owner, publicID)
	if err != nil {
		return Item{}, err
	}

	return s.GetItem(ctx, owner, item.ID)
}

func (s *OrganizationService) ListItems(
	ctx context.Context,
	owner, listID string,
	f OrganizationFilter,
) ([]Item, error) {
	// Fetch the complete list before deriving hierarchy projections. Applying
	// parent filters in the repository first would hide ancestors and siblings
	// needed to compute depth, parent type, and descendant membership.
	items, err := s.repository.ListItems(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	if batchResolver, ok := s.resolver.(BatchSourceResolver); ok {
		items, err = s.resolveItemsBatch(ctx, items, batchResolver)
		if err != nil {
			return nil, err
		}
	} else {
		for i := range items {
			items[i], err = s.resolveItem(ctx, items[i])
			if err != nil {
				return nil, err
			}
		}
	}

	byID := make(map[string]int, len(items))
	for i := range items {
		byID[items[i].ID] = i
	}

	children := make(map[string]bool, len(items))
	for i := range items {
		item := &items[i]
		item.Depth = 0
		seen := map[string]bool{item.ID: true}

		parentID := item.ParentID
		for parentID != "" {
			parentIndex, ok := byID[parentID]
			if !ok || seen[parentID] || item.Depth >= maxItemHierarchyDepth {
				break
			}

			seen[parentID] = true

			parent := items[parentIndex]
			if item.Depth == 0 {
				item.ParentType = parent.Type
			}

			children[parentID] = true
			item.Depth++
			parentID = parent.ParentID
		}
	}

	for i := range items {
		items[i].IsParent = children[items[i].ID]
	}

	items = s.filterHierarchyItems(ctx, owner, items, f)

	if !f.IncludePending {
		list, listErr := s.repository.GetOrganizationList(ctx, owner, listID)
		if listErr == nil {
			items = withoutPending(list, items)
		}
	}

	return items, nil
}

func (s *OrganizationService) SearchRelationChoiceItems(
	ctx context.Context,
	owner, query string,
	limit int,
) ([]Item, error) {
	repository, ok := s.repository.(RelationChoiceItemRepository)
	if !ok || owner == "" || limit < 1 || limit > 50 {
		return nil, domain.ErrInvalid
	}

	return repository.SearchRelationChoiceItems(ctx, owner, query, limit)
}

func (s *OrganizationService) resolveItemsBatch(
	ctx context.Context,
	items []Item,
	resolver BatchSourceResolver,
) ([]Item, error) {
	type pendingResolution struct {
		itemIndex int
		fieldKey  string
		resource  bool
		ref       ResourceRef
	}

	pendingByOwner := make(map[string][]pendingResolution)

	for itemIndex, item := range items {
		if item.Resource != nil {
			pendingByOwner[item.OwnerID] = append(pendingByOwner[item.OwnerID], pendingResolution{
				itemIndex: itemIndex, resource: true, ref: *item.Resource,
			})
		}

		for key, value := range item.Fields {
			if value.Relation != nil {
				pendingByOwner[item.OwnerID] = append(pendingByOwner[item.OwnerID], pendingResolution{
					itemIndex: itemIndex, fieldKey: key,
					ref: ResourceRef{Domain: value.Relation.Domain, ID: value.Relation.ID},
				})
			}
		}
	}

	for owner, pending := range pendingByOwner {
		refs := make([]ResourceRef, len(pending))
		for index := range pending {
			refs[index] = pending[index].ref
		}

		sources, err := resolver.ResolveSources(ctx, owner, refs)
		if err != nil {
			return nil, err
		}

		if len(sources) != len(pending) {
			return nil, fmt.Errorf("incomplete source resolution")
		}

		for index, resolution := range pending {
			item := &items[resolution.itemIndex]

			source := sources[index]
			if resolution.resource {
				item.Source = &source
				items[resolution.itemIndex] = projectResolvedSource(*item, source)

				continue
			}

			value := item.Fields[resolution.fieldKey]
			value.Relation.Label = source.Title
			value.Relation.Available = &source.Available
			value.Relation.Archived = &source.Archived
			item.Fields[resolution.fieldKey] = value
		}
	}

	return items, nil
}

func (s *OrganizationService) filterHierarchyItems(
	ctx context.Context,
	owner string,
	items []Item,
	f OrganizationFilter,
) []Item {
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		if f.Archived != nil && (item.ArchivedAt != nil) != *f.Archived {
			continue
		}

		if f.HasParent != nil && (item.ParentID != "") != *f.HasParent {
			continue
		}

		if f.IsParent != nil && item.IsParent != *f.IsParent {
			continue
		}

		if f.ParentID != "" && item.ParentID != f.ParentID {
			continue
		}

		if f.Depth != nil && item.Depth != *f.Depth {
			continue
		}

		if f.ParentType != "" && item.ParentType != f.ParentType {
			continue
		}

		if f.DescendantsOf != "" && !s.isDescendantOf(ctx, owner, item, f.DescendantsOf) {
			continue
		}

		filtered = append(filtered, item)
	}

	return filtered
}

func (s *OrganizationService) ListStatusAgeItems(
	ctx context.Context,
	owner, listID, status string,
	cutoff time.Time,
	cursor string,
	limit int,
) (StatusAgeItemPage, error) {
	repository, ok := s.repository.(StatusAgeItemRepository)
	if !ok || owner == "" || listID == "" || status == "" || cutoff.IsZero() || limit < 1 || limit > 200 {
		return StatusAgeItemPage{}, domain.ErrInvalid
	}

	page, err := repository.ListStatusAgeItems(ctx, owner, listID, status, cutoff.UTC(), cursor, limit)
	if err != nil {
		return StatusAgeItemPage{}, err
	}

	for i := range page.Items {
		page.Items[i], err = s.resolveItem(ctx, page.Items[i])
		if err != nil {
			return StatusAgeItemPage{}, err
		}
	}

	if page.HasMore && (page.NextCursor == "" || page.NextCursor == cursor) {
		return StatusAgeItemPage{}, domain.ErrInvalid
	}

	return page, nil
}

func (s *OrganizationService) isDescendantOf(ctx context.Context, owner string, item Item, ancestorID string) bool {
	seen := map[string]bool{item.ID: true}

	parentID := item.ParentID
	for depth := 0; parentID != "" && depth < maxItemHierarchyDepth; depth++ {
		if parentID == ancestorID {
			return true
		}

		if seen[parentID] {
			return false
		}

		seen[parentID] = true

		parent, err := s.repository.GetItem(ctx, owner, parentID)
		if err != nil {
			return false
		}

		parentID = parent.ParentID
	}

	return false
}

const maxItemHierarchyDepth = 64

func (s *OrganizationService) validateItemParent(ctx context.Context, owner, listID, itemID, parentID string) error {
	if parentID == "" {
		return nil
	}

	seen := map[string]bool{itemID: true}
	current := parentID
	parentDepth := -1

	for depth := 0; current != ""; depth++ {
		if depth >= maxItemHierarchyDepth {
			return message.DepthExceeded.As(domain.ErrInvalid)
		}

		if seen[current] {
			return message.ParentCycle.As(domain.ErrInvalid)
		}

		seen[current] = true
		parentDepth++

		parent, err := s.repository.GetItem(ctx, owner, current)
		if err != nil {
			return message.ParentNotFound.As(domain.ErrInvalid)
		}

		if parent.ListID != listID || parent.IsArchived() {
			return message.ParentUnavailable.As(domain.ErrInvalid)
		}

		current = parent.ParentID
	}

	items, err := s.repository.ListItems(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return err
	}

	subtreeDepth := 0

	for _, candidate := range items {
		if candidate.ID == itemID {
			continue
		}

		ancestor := candidate.ParentID
		seenAncestors := map[string]bool{candidate.ID: true}

		distance := 1
		for ancestor != "" && !seenAncestors[ancestor] && distance <= maxItemHierarchyDepth {
			if ancestor == itemID && distance > subtreeDepth {
				subtreeDepth = distance

				break
			}

			seenAncestors[ancestor] = true

			parent, getErr := s.repository.GetItem(ctx, owner, ancestor)
			if getErr != nil {
				break
			}

			ancestor = parent.ParentID
			distance++
		}
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return err
	}

	maxDepth := list.MaxItemDepth
	if maxDepth == 0 {
		maxDepth = maxItemHierarchyDepth
	}

	if parentDepth+1+subtreeDepth > maxDepth {
		return message.DepthExceeded.As(domain.ErrInvalid)
	}

	return nil
}

// SetItemParent attaches an item to a parent or detaches it from the hierarchy.
func (s *OrganizationService) SetItemParent(
	ctx context.Context,
	owner, id, parentID string,
	version uint64,
) (Item, error) {
	item, err := s.repository.GetItem(ctx, owner, id)
	if err != nil {
		return Item{}, err
	}

	if item.Version != version {
		return Item{}, domain.ErrConflict
	}

	if item.IsArchived() {
		return Item{}, domain.ErrArchived
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, item.ListID)
	if err != nil {
		return Item{}, err
	}

	if list.Capability == ListCapabilityProjected {
		return Item{}, message.ListReadOnly.As(domain.ErrInvalid)
	}

	if err = s.validateItemParent(ctx, owner, item.ListID, item.ID, parentID); err != nil {
		return Item{}, err
	}

	item.ParentID = parentID
	item.Version++

	item.UpdatedAt = s.clock.Now().UTC()
	if err = s.repository.UpdateItem(ctx, item); err != nil {
		return Item{}, err
	}

	return s.GetItem(ctx, owner, id)
}

func (s *OrganizationService) resolveItem(ctx context.Context, item Item) (Item, error) {
	if item.Resource == nil || s.resolver == nil {
		return s.resolveFieldRelations(ctx, item)
	}

	source, err := s.resolver.ResolveSource(ctx, item.OwnerID, *item.Resource)
	if err != nil {
		return Item{}, err
	}

	item.Source = &source
	item = projectResolvedSource(item, source)

	return s.resolveFieldRelations(ctx, item)
}

func projectResolvedSource(item Item, source ResolvedSource) Item {
	if !source.Available {
		return item
	}

	if source.Title != "" {
		item.Title = source.Title
	}

	if source.Status != "" {
		item.Status = source.Status
	}

	if source.Date != nil {
		item.DueAt = source.Date
	}

	// System-list fields are a read-only view of current source values. Their
	// IDs remain stable when V28 renames a system list to its canonical ID. They
	// are added to the response only; the persisted item remains a link.
	fieldNamespace, isSystemList := SystemFieldNamespace(item.ListID)
	if !isSystemList {
		return item
	}

	for name, value := range source.Fields {
		item.Fields = setProjectedField(item.Fields, fieldNamespace+":"+name, value)
	}

	if source.Amount != nil {
		item.Fields = setProjectedField(item.Fields, fieldNamespace+":amountCents", CustomValue{
			Type: FieldAmount, Amount: source.Amount,
		})
	}

	if source.Date != nil {
		item.Fields = setProjectedField(item.Fields, fieldNamespace+":occurredAt", CustomValue{
			Type: FieldDate, Date: source.Date,
		})
	}

	return item
}

func setProjectedField(fields map[string]CustomValue, id string, value CustomValue) map[string]CustomValue {
	if fields == nil {
		fields = map[string]CustomValue{}
	}

	fields[id] = value

	return fields
}

func (s *OrganizationService) resolveFieldRelations(ctx context.Context, item Item) (Item, error) {
	if s.resolver == nil {
		return item, nil
	}

	for key, value := range item.Fields {
		if value.Relation == nil {
			continue
		}

		source, err := s.resolver.ResolveSource(ctx, item.OwnerID, ResourceRef{
			Domain: value.Relation.Domain, ID: value.Relation.ID,
		})
		if err != nil {
			return Item{}, err
		}

		value.Relation.Label = source.Title
		value.Relation.Available = &source.Available
		value.Relation.Archived = &source.Archived
		item.Fields[key] = value
	}

	return item, nil
}

func preserveItemSourceState(cur Item, item *Item) error {
	// A caller that does not know about the internal source marker (for
	// example, a normal UI edit) must preserve it. Provider syncs carry a
	// non-zero snapshot version; reject any projection older than the item.
	if item.GitHubIssueSourceVersion != 0 &&
		cur.GitHubIssueSourceVersion > item.GitHubIssueSourceVersion {
		return domain.ErrConflict
	}

	if item.GitHubIssueSourceVersion == 0 {
		item.GitHubIssueSourceVersion = cur.GitHubIssueSourceVersion
	}

	if item.GitHubIssueProjectedStatus == "" {
		item.GitHubIssueProjectedStatus = cur.GitHubIssueProjectedStatus
	}

	return nil
}

func (s *OrganizationService) UpdateItem(ctx context.Context, item Item) (Item, error) {
	cur, err := s.repository.GetItem(ctx, item.OwnerID, item.ID)
	if err != nil {
		return Item{}, err
	}

	if cur.IsArchived() {
		return Item{}, domain.ErrArchived
	}

	if cur.Version != item.Version {
		return Item{}, domain.ErrConflict
	}

	if err = preserveItemSourceState(cur, &item); err != nil {
		return Item{}, err
	}

	sourceList, err := s.repository.GetOrganizationList(ctx, item.OwnerID, cur.ListID)
	if err != nil {
		return Item{}, err
	}

	if sourceList.Capability == ListCapabilityProjected {
		return Item{}, message.ListReadOnly.As(domain.ErrInvalid)
	}

	list := sourceList
	if item.ListID != cur.ListID {
		list, err = s.repository.GetOrganizationList(ctx, item.OwnerID, item.ListID)
		if err != nil {
			return Item{}, err
		}

		if list.Capability == ListCapabilityProjected {
			return Item{}, message.ListReadOnly.As(domain.ErrInvalid)
		}
	}

	if item.Resource != nil && item.Resource.Domain != list.Domain {
		return Item{}, fmt.Errorf("%w: the domain of the reference differs from the list", domain.ErrInvalid)
	}

	if err = validateItemStatusChange(cur, &item, list); err != nil {
		return Item{}, err
	}

	if err = guardPendingStatus(ctx, cur, item, list); err != nil {
		return Item{}, err
	}

	item.Version++
	item.CreatedAt, item.Archive = cur.CreatedAt, cur.Archive
	item.PublicID = cur.PublicID
	item.ItemPrefix = ""
	item.IdempotencyKey = cur.IdempotencyKey
	item.IdempotencyFingerprint = cur.IdempotencyFingerprint
	item.ParentID = cur.ParentID

	item.Fields, err = s.normalizeItemFields(ctx, item.OwnerID, list.ID, item.Fields, false)
	if err != nil {
		return Item{}, err
	}
	// Callers that do not edit checklists (status moves, bulk, provider syncs)
	// send none and must not erase them; an empty list clears them.
	if item.Checklists == nil {
		item.Checklists = cur.Checklists
	} else if item.Checklists, err = NormalizeChecklists(item.Checklists); err != nil {
		return Item{}, err
	}

	now := s.clock.Now().UTC()
	if cur.Status != item.Status || cur.StatusChangedAt.IsZero() {
		item.StatusChangedAt = now
	} else {
		item.StatusChangedAt = cur.StatusChangedAt
	}

	item.UpdatedAt = now
	// A caller that does not send assignees keeps them.
	if item.Assignees == nil {
		item.Assignees = cur.Assignees
	}

	if err := item.Validate(); err != nil {
		return Item{}, err
	}

	if err := s.checkAssignees(ctx, item, cur.Assignees); err != nil {
		return Item{}, err
	}

	if err := s.repository.UpdateItem(ctx, item); err != nil {
		return Item{}, err
	}

	item, err = s.applyStatusChanges(ctx, cur, item)
	if err != nil {
		return Item{}, err
	}

	s.announceAssignees(ctx, item, cur.Assignees)

	if itemNewlyCompleted(cur, sourceList.EffectiveStatuses(), item, list.EffectiveStatuses()) {
		s.notifyResolvedDependencies(ctx, item.OwnerID, item, list.SpaceID)
	}

	return item, nil
}

func (s *OrganizationService) applyStatusChanges(
	ctx context.Context,
	before, after Item,
) (Item, error) {
	if s.statusChanges == nil || before.Status == after.Status {
		return after, nil
	}

	updated, _, err := s.statusChanges.StatusChanged(ctx, before, after)
	if err != nil {
		return Item{}, err
	}

	return updated, nil
}

func itemNewlyCompleted(before Item, beforeStatuses []ListStatus, after Item, afterStatuses []ListStatus) bool {
	wasComplete := before.CompletedAt != nil || IsFinalStatus(beforeStatuses, before.Status)
	isComplete := after.CompletedAt != nil || IsFinalStatus(afterStatuses, after.Status)

	return !wasComplete && isComplete
}

// BulkUpdateItems validates a common change against every item, then persists
// the prepared items in one repository operation. The repository owns the
// optimistic version checks so concurrent writes cannot silently overwrite a
// subset of the selection.
func (s *OrganizationService) BulkUpdateItems(
	ctx context.Context,
	owner, listID string,
	targets []ItemVersion,
	changes ItemBulkChanges,
) ([]ItemBulkUpdateResult, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}

	if strings.TrimSpace(listID) == "" || len(targets) == 0 || len(targets) > 1000 {
		return nil, message.SelectionInvalid.As(domain.ErrInvalid)
	}

	if itemBulkChangesEmpty(changes) && !itemBulkTargetsHaveOrder(targets) {
		return nil, message.SelectionUnchanged.As(domain.ErrInvalid)
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return nil, err
	}

	if list.Capability == ListCapabilityProjected {
		return nil, message.ListReadOnly.As(domain.ErrInvalid)
	}

	if changes.Status != nil {
		if err = validateItemStatus(list, *changes.Status); err != nil {
			return nil, err
		}
	}

	ids, wanted, err := indexItemBulkTargets(targets)
	if err != nil {
		return nil, err
	}

	currentItems, err := s.repository.GetItemsByIDs(ctx, owner, ids)
	if err != nil {
		return nil, err
	}

	if len(currentItems) != len(targets) {
		return nil, domain.ErrNotFound
	}

	definitions, err := s.repository.ListFieldDefinitions(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	definitions = append(definitions, standardFields(list)...)

	now := s.clock.Now().UTC()
	statuses := list.EffectiveStatuses()
	updatedItems := make([]Item, 0, len(targets))
	results := make([]ItemBulkUpdateResult, 0, len(targets))

	for _, current := range currentItems {
		if current.ListID != listID || current.Resource != nil {
			return nil, message.SelectionReadOnly.As(domain.ErrInvalid)
		}

		if current.IsArchived() {
			return nil, domain.ErrArchived
		}

		if current.Version != wanted[current.ID].Version {
			return nil, domain.ErrConflict
		}

		updated, prepareErr := prepareBulkItem(current, wanted[current.ID], changes, definitions, statuses, now)
		if prepareErr != nil {
			return nil, prepareErr
		}

		if err = updated.Validate(); err != nil {
			return nil, err
		}

		updatedItems = append(updatedItems, updated)
		results = append(results, ItemBulkUpdateResult{Before: current, Updated: updated})
	}

	if err = s.repository.BulkUpdateItems(ctx, updatedItems); err != nil {
		return nil, err
	}

	for _, result := range results {
		if itemNewlyCompleted(result.Before, statuses, result.Updated, statuses) {
			s.notifyResolvedDependencies(ctx, owner, result.Updated, list.SpaceID)
		}
	}

	return results, nil
}

func itemBulkChangesEmpty(changes ItemBulkChanges) bool {
	return changes.Type == nil && changes.Title == nil && changes.Description == nil &&
		changes.Status == nil && changes.Owner == nil && !changes.DueAtSet && len(changes.Fields) == 0
}

func itemBulkTargetsHaveOrder(targets []ItemVersion) bool {
	for _, target := range targets {
		if target.Order != nil {
			return true
		}
	}

	return false
}

func indexItemBulkTargets(targets []ItemVersion) ([]string, map[string]ItemVersion, error) {
	ids := make([]string, len(targets))

	wanted := make(map[string]ItemVersion, len(targets))
	for index, target := range targets {
		if strings.TrimSpace(target.ID) == "" || target.Version == 0 {
			return nil, nil, message.SelectionInvalid.As(domain.ErrInvalid)
		}

		if _, exists := wanted[target.ID]; exists {
			return nil, nil, message.SelectionInvalid.As(domain.ErrInvalid)
		}

		ids[index] = target.ID
		wanted[target.ID] = target
	}

	return ids, wanted, nil
}

func prepareBulkItem(
	current Item,
	target ItemVersion,
	changes ItemBulkChanges,
	definitions []FieldDefinition,
	statuses []ListStatus,
	now time.Time,
) (Item, error) {
	updated := current
	if changes.Type != nil {
		updated.Type = *changes.Type
	}

	if changes.Title != nil {
		updated.Title = *changes.Title
	}

	if changes.Description != nil {
		updated.Description = *changes.Description
	}

	if changes.Status != nil {
		wasComplete := IsFinalStatus(statuses, current.Status)
		isComplete := IsFinalStatus(statuses, *changes.Status)

		updated.Status = *changes.Status
		if isComplete && !wasComplete && updated.CompletedAt == nil {
			updated.CompletedAt = &now
		} else if !isComplete {
			updated.CompletedAt = nil
		}
	}

	if changes.Owner != nil {
		updated.Owner = *changes.Owner
	}

	if changes.DueAtSet {
		updated.DueAt = changes.DueAt
	}

	if target.Order != nil {
		updated.Order = *target.Order
	}

	if len(changes.Fields) > 0 {
		updated.Fields = make(map[string]CustomValue, len(current.Fields)+len(changes.Fields))
		for id, value := range current.Fields {
			updated.Fields[id] = value
		}

		for id, value := range changes.Fields {
			if strings.TrimSpace(id) == "" {
				return Item{}, message.FieldUnknown.As(domain.ErrInvalid)
			}

			if value == nil {
				delete(updated.Fields, id)

				continue
			}

			updated.Fields[id] = *value
		}
	}

	var err error

	updated.Fields, err = normalizeItemFieldsWithDefinitions(updated.Fields, false, definitions)
	if err != nil {
		return Item{}, err
	}

	updated.Version++
	updated.UpdatedAt = now

	return updated, nil
}

// normalizeItemFields keeps the wire format small and applies defaults from the
// list schema. Unknown keys remain readable for old migrated items; keys that
// have a current definition are always checked against that definition.
func (s *OrganizationService) normalizeItemFields(
	ctx context.Context,
	owner, listID string,
	fields map[string]CustomValue,
	applyDefaults bool,
) (map[string]CustomValue, error) {
	definitions, err := s.repository.ListFieldDefinitions(ctx, owner, listID, OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return nil, err
	}

	definitions = append(definitions, standardFields(list)...)

	return normalizeItemFieldsWithDefinitions(fields, applyDefaults, definitions)
}

func normalizeItemFieldsWithDefinitions(
	fields map[string]CustomValue,
	applyDefaults bool,
	definitions []FieldDefinition,
) (map[string]CustomValue, error) {
	result := persistedRelationValues(fields)
	if result == nil {
		result = make(map[string]CustomValue)
	}

	byID := fieldDefinitionByID(definitions)

	for _, definition := range definitions {
		if definition.IsArchived() {
			continue
		}

		value, exists := result[definition.ID]
		if !exists && applyDefaults {
			if definition.Default == nil {
				continue
			}

			value = *definition.Default
			result[definition.ID] = value
		}

		if !exists {
			continue
		}

		if err := validateFieldValue(definition, value); err != nil {
			return nil, err
		}

		if definition.Type == FieldTags {
			sort.Strings(value.Options)
			result[definition.ID] = value
		}
	}

	for key, value := range result {
		if _, known := byID[key]; known {
			continue
		}

		if err := validateCustomValue(value); err != nil {
			return nil, err
		}
	}

	return result, nil
}

func fieldDefinitionByID(definitions []FieldDefinition) map[string]FieldDefinition {
	byID := make(map[string]FieldDefinition, len(definitions))
	for _, definition := range definitions {
		byID[definition.ID] = definition
	}

	return byID
}

func persistedRelationValues(fields map[string]CustomValue) map[string]CustomValue {
	if fields == nil {
		return nil
	}

	result := make(map[string]CustomValue, len(fields))
	for key, value := range fields {
		if value.Relation != nil {
			value.Relation = &RelationValue{Domain: value.Relation.Domain, ID: value.Relation.ID}
		}

		result[key] = value
	}

	return result
}

func (s *OrganizationService) ArchiveItem(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (Item, error) {
	item, err := s.repository.GetItem(ctx, owner, id)
	if err != nil {
		return Item{}, err
	}

	list, err := s.repository.GetOrganizationList(ctx, owner, item.ListID)
	if err != nil {
		return Item{}, err
	}

	if list.Capability == ListCapabilityProjected {
		return Item{}, message.ListReadOnly.As(domain.ErrInvalid)
	}

	if item.Version != version {
		return Item{}, domain.ErrConflict
	}

	if restore {
		err = item.Restore()
	} else {
		err = item.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return Item{}, err
	}

	item.Version++
	item.UpdatedAt = s.clock.Now().UTC()

	return item, s.repository.UpdateItem(ctx, item)
}

func (s *OrganizationService) CreateField(
	ctx context.Context,
	owner, listID string,
	field FieldDefinition,
) (FieldDefinition, error) {
	if field.Type == FieldTags {
		return FieldDefinition{}, message.FieldTagsStandard.As(domain.ErrInvalid)
	}

	field.ID, field.OwnerID, field.ListID, field.Version = uuid.NewV7().String(), owner, listID, 1
	now := s.clock.Now().UTC()

	field.CreatedAt, field.UpdatedAt = now, now
	if err := field.Validate(); err != nil {
		return FieldDefinition{}, err
	}

	return field, s.repository.CreateFieldDefinition(ctx, field)
}

func (s *OrganizationService) ListFields(
	ctx context.Context,
	owner, listID string,
	f OrganizationFilter,
) ([]FieldDefinition, error) {
	list, err := s.repository.GetOrganizationList(ctx, owner, listID)
	if err != nil {
		return nil, err
	}

	if list.IsArchived() {
		return nil, domain.ErrArchived
	}

	// Standard properties are virtual descriptors. No field documents are created
	// for a list; their values live on the item and the tag catalogue on the list.
	fields, err := s.repository.ListFieldDefinitions(ctx, owner, listID, f)
	if err != nil {
		return nil, err
	}

	visible := make([]FieldDefinition, 0, len(fields)+2)
	for _, field := range fields {
		if _, standard := standardFieldID(field.ID); !standard {
			visible = append(visible, field)
		}
	}

	if f.Archived != nil && *f.Archived {
		return visible, nil
	}

	return append(visible, standardFields(list)...), nil
}

func standardTagsFieldID(listID string) string     { return "standard:tags:" + listID }
func standardPriorityFieldID(listID string) string { return "standard:priority:" + listID }

// StandardFieldIDs are stable addresses for view configurations, not persisted
// field definitions. The Mongo adapter maps them to native item properties.
func StandardTagsFieldID(listID string) string     { return standardTagsFieldID(listID) }
func StandardPriorityFieldID(listID string) string { return standardPriorityFieldID(listID) }

func standardPriorityOptions(list OrganizationList) []string {
	if len(list.PriorityOptions) > 0 {
		return slices.Clone(list.PriorityOptions)
	}

	return slices.Clone(defaultPriorityOptions)
}

func standardFields(list OrganizationList) []FieldDefinition {
	var priorityDefault, tagsDefault *CustomValue
	if list.StandardPriorityDefault != "" {
		priorityDefault = &CustomValue{Type: FieldSelect, Option: list.StandardPriorityDefault}
	}

	if len(list.StandardTagsDefault) > 0 {
		tagsDefault = &CustomValue{Type: FieldTags, Options: append([]string(nil), list.StandardTagsDefault...)}
	}

	return []FieldDefinition{
		{
			ID: standardPriorityFieldID(list.ID), ListID: list.ID, OwnerID: list.OwnerID,
			Name: cmp.Or(list.PriorityName, defaultPriorityName),
			Type: FieldSelect, Provenance: standardPriorityProvenance,
			Options: standardPriorityOptions(list), Default: priorityDefault, Version: 1, Order: -2,
		},
		{
			ID: standardTagsFieldID(list.ID), ListID: list.ID, OwnerID: list.OwnerID,
			Name: "Tags", Type: FieldTags, Provenance: "standard:tags",
			Options: append([]string{}, list.TagOptions...), Default: tagsDefault, Version: list.Version, Order: -1,
		},
	}
}

func standardFieldID(id string) (listID string, ok bool) {
	for _, prefix := range []string{"standard:priority:", "standard:tags:"} {
		if strings.HasPrefix(id, prefix) && len(id) > len(prefix) {
			return strings.TrimPrefix(id, prefix), true
		}
	}

	return "", false
}

func (s *OrganizationService) GetField(ctx context.Context, owner, id string) (FieldDefinition, error) {
	if listID, ok := standardFieldID(id); ok {
		list, err := s.repository.GetOrganizationList(ctx, owner, listID)
		if err != nil {
			return FieldDefinition{}, err
		}

		for _, field := range standardFields(list) {
			if field.ID == id {
				return field, nil
			}
		}
	}

	return s.repository.GetFieldDefinition(ctx, owner, id)
}

func (s *OrganizationService) updateStandardField(
	ctx context.Context,
	field FieldDefinition,
	listID string,
) (FieldDefinition, error) {
	if field.ListID != listID {
		return FieldDefinition{}, domain.ErrInvalid
	}

	cur, err := s.GetField(ctx, field.OwnerID, field.ID)
	if err != nil {
		return FieldDefinition{}, err
	}

	if cur.Version != field.Version {
		return FieldDefinition{}, domain.ErrConflict
	}

	if field.Type != cur.Type {
		return FieldDefinition{}, domain.ErrInvalid
	}

	if cur.Type == FieldSelect {
		if !reflect.DeepEqual(field.Options, cur.Options) {
			return FieldDefinition{}, domain.ErrInvalid
		}

		return cur, nil
	}

	if err = field.Validate(); err != nil {
		return FieldDefinition{}, err
	}

	if err = s.validateStandardTagsUpdate(ctx, cur, field); err != nil {
		return FieldDefinition{}, err
	}

	list, err := s.repository.GetOrganizationList(ctx, field.OwnerID, listID)
	if err != nil {
		return FieldDefinition{}, err
	}

	if list.Version != field.Version {
		return FieldDefinition{}, domain.ErrConflict
	}

	list.TagOptions = append([]string(nil), field.Options...)
	list.Version++

	list.UpdatedAt = s.clock.Now().UTC()
	if err = s.repository.UpdateOrganizationList(ctx, list); err != nil {
		return FieldDefinition{}, err
	}

	return standardFields(list)[1], nil
}

func (s *OrganizationService) UpdateField(ctx context.Context, field FieldDefinition) (FieldDefinition, error) {
	if listID, ok := standardFieldID(field.ID); ok {
		return s.updateStandardField(ctx, field, listID)
	}

	cur, err := s.repository.GetFieldDefinition(ctx, field.OwnerID, field.ID)
	if err != nil {
		return FieldDefinition{}, err
	}

	if cur.IsArchived() {
		return FieldDefinition{}, domain.ErrArchived
	}

	if cur.Version != field.Version {
		return FieldDefinition{}, domain.ErrConflict
	}

	if cur.ID == standardPriorityFieldID(cur.ListID) {
		if field.ListID != cur.ListID || field.Type != FieldSelect ||
			!reflect.DeepEqual(field.Options, cur.Options) {
			return FieldDefinition{}, message.FieldPriorityStandard.As(domain.ErrInvalid)
		}

		field.Name, field.Type, field.Options, field.Provenance = cur.Name, cur.Type, cur.Options, cur.Provenance
	}

	if cur.Type == FieldTags {
		if err := s.validateStandardTagsUpdate(ctx, cur, field); err != nil {
			return FieldDefinition{}, err
		}

		field.Name, field.Type, field.Provenance = cur.Name, cur.Type, cur.Provenance
	}

	field.Version++
	field.CreatedAt, field.Archive = cur.CreatedAt, cur.Archive

	field.UpdatedAt = s.clock.Now().UTC()
	if err := field.Validate(); err != nil {
		return FieldDefinition{}, err
	}

	return field, s.repository.UpdateFieldDefinition(ctx, field)
}

func (s *OrganizationService) validateStandardTagsUpdate(
	ctx context.Context,
	current, updated FieldDefinition,
) error {
	if current.ID != standardTagsFieldID(current.ListID) ||
		updated.ListID != current.ListID || updated.Type != FieldTags {
		return message.FieldTagsInvalid.As(domain.ErrInvalid)
	}

	list, err := s.repository.GetOrganizationList(ctx, current.OwnerID, current.ListID)
	if err != nil {
		return err
	}

	if list.Capability == ListCapabilityProjected {
		return message.ListReadOnly.As(domain.ErrInvalid)
	}

	items, err := s.repository.ListItems(ctx, current.OwnerID, current.ListID, OrganizationFilter{})
	if err != nil {
		return err
	}

	allowed := make(map[string]struct{}, len(updated.Options))
	for _, option := range updated.Options {
		allowed[option] = struct{}{}
	}

	for _, tag := range list.StandardTagsDefault {
		if _, ok := allowed[tag]; !ok {
			return message.TagIsDefault.As(domain.ErrConflict, "tag", tag)
		}
	}

	for _, item := range items {
		for _, tag := range item.Fields[current.ID].Options {
			if _, ok := allowed[tag]; !ok {
				return message.TagInUse.As(domain.ErrConflict, "tag", tag)
			}
		}
	}

	return nil
}

func (s *OrganizationService) ArchiveField(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (FieldDefinition, error) {
	if _, ok := standardFieldID(id); ok {
		return FieldDefinition{}, domain.ErrInvalid
	}

	field, err := s.repository.GetFieldDefinition(ctx, owner, id)
	if err != nil {
		return FieldDefinition{}, err
	}

	if strings.HasPrefix(field.Provenance, "migrated:standard:") {
		return FieldDefinition{}, domain.ErrInvalid
	}

	if field.Version != version {
		return FieldDefinition{}, domain.ErrConflict
	}

	if field.Type == FieldTags || field.ID == standardPriorityFieldID(field.ListID) {
		return FieldDefinition{}, message.FieldStandardKept.As(domain.ErrInvalid)
	}

	if restore {
		err = field.Restore()
	} else {
		err = field.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return FieldDefinition{}, err
	}

	field.Version++
	field.UpdatedAt = s.clock.Now().UTC()

	return field, s.repository.UpdateFieldDefinition(ctx, field)
}
