package listtransfer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

// Organization is the part of the organization service the import uses.
type Organization interface {
	ListSpaces(ctx context.Context, owner string, f productivity.OrganizationFilter) ([]productivity.Space, error)
	CreateSpace(ctx context.Context, owner string, space productivity.Space) (productivity.Space, error)
	ListFolders(ctx context.Context, owner string, f productivity.OrganizationFilter) ([]productivity.Folder, error)
	CreateFolder(ctx context.Context, owner string, folder productivity.Folder) (productivity.Folder, error)
	ListItemPrefixes(ctx context.Context, owner string) ([]string, error)
	CreateItemPrefix(ctx context.Context, owner, prefix string) error
	CreateList(
		ctx context.Context,
		owner string,
		list productivity.OrganizationList,
	) (productivity.OrganizationList, error)
	CreateField(
		ctx context.Context,
		owner, listID string,
		field productivity.FieldDefinition,
	) (productivity.FieldDefinition, error)
	CreateImportedItem(ctx context.Context, owner, listID string, item productivity.Item) (productivity.Item, error)
	GetItemByPublicID(ctx context.Context, owner, publicID string) (productivity.Item, error)
	ArchiveItem(ctx context.Context, owner, id string, version uint64, restore bool) (productivity.Item, error)
}

// Configuration creates the task types of a space.
type Configuration interface {
	ListTaskTypes(ctx context.Context, owner, workspace string, archived *bool) ([]productivity.TaskType, error)
	CreateTaskType(ctx context.Context, v productivity.TaskType) (productivity.TaskType, error)
}

// Result reports what an import created. Warnings are data that was not
// imported; the caller shows them instead of hiding the loss.
type Result struct {
	ListID   string   `json:"listId"`
	SpaceID  string   `json:"spaceId"`
	Items    int      `json:"items"`
	Fields   int      `json:"fields"`
	Types    int      `json:"types"`
	Warnings []string `json:"warnings"`
}

// Importer writes a decoded bundle into an instance, keeping public item IDs.
type Importer struct {
	organization  Organization
	configuration Configuration
}

func NewImporter(organization Organization, configuration Configuration) *Importer {
	return &Importer{organization: organization, configuration: configuration}
}

// Import creates the list and its items for owner. It refuses a bundle whose
// public IDs already exist, before writing anything. A failure while writing
// items stops the import and reports the created list so it can be removed.
func (i *Importer) Import(ctx context.Context, owner string, bundle Bundle) (Result, error) {
	if strings.TrimSpace(owner) == "" {
		return Result{}, fmt.Errorf("%w: owner required", domain.ErrInvalid)
	}

	for _, item := range bundle.Items {
		_, err := i.organization.GetItemByPublicID(ctx, owner, item.PublicID)
		if err == nil {
			return Result{}, fmt.Errorf("%w: public ID %s already exists", domain.ErrConflict, item.PublicID)
		}

		if !errors.Is(err, domain.ErrNotFound) {
			return Result{}, err
		}
	}

	plan, err := productivity.PlanImportedItems(bundle.List.ID, bundle.Items, bundle.List.MaxItemDepth)
	if err != nil {
		return Result{}, err
	}

	result := Result{Warnings: []string{}}
	for _, limitation := range bundle.Limitations {
		result.Warnings = append(result.Warnings, "not exported by the source: "+limitation)
	}

	if err = i.ensurePrefixes(ctx, owner, bundle); err != nil {
		return Result{}, err
	}

	list := bundle.List
	list.TagOptions, list.StandardPriorityDefault = bundle.Settings.TagOptions, bundle.Settings.StandardPriorityDefault
	list.StandardTagsDefault = bundle.Settings.StandardTagsDefault
	list.ItemPrefixSet, list.ArchivedAt = true, nil

	for _, field := range bundle.Fields {
		if kind, standard := standardFieldKind(field.ID); standard && kind == "priority" && len(field.Options) > 0 {
			list.PriorityName, list.PriorityOptions = field.Name, slices.Clone(field.Options)
		}
	}

	if list.SpaceID, list.FolderID, err = i.place(ctx, owner, bundle); err != nil {
		return result, err
	}

	created, err := i.organization.CreateList(ctx, owner, list)
	if err != nil {
		return result, err
	}

	result.ListID, result.SpaceID = created.ID, created.SpaceID

	fieldIDs := map[string]string{}

	for _, field := range bundle.Fields {
		// Every list already has its priority and tags: point the values to those of the new list.
		if kind, standard := standardFieldKind(field.ID); standard {
			fieldIDs[field.ID] = "standard:" + kind + ":" + created.ID

			continue
		}

		if field.IsArchived() {
			result.Warnings = append(result.Warnings, "archived field skipped: "+field.Name)

			continue
		}

		next, fieldErr := i.organization.CreateField(ctx, owner, created.ID, field)
		if fieldErr != nil {
			return result, partialFailure(created.ID, fmt.Errorf("field %q: %w", field.Name, fieldErr))
		}

		fieldIDs[field.ID] = next.ID
		result.Fields++
	}

	i.importTypes(ctx, owner, created.SpaceID, bundle, &result)

	if len(bundle.Templates) > 0 || len(bundle.Views) > 0 {
		result.Warnings = append(
			result.Warnings,
			fmt.Sprintf(
				"%d templates and %d views were not imported; set them up again",
				len(bundle.Templates),
				len(bundle.Views),
			),
		)
	}

	if err = i.importItems(ctx, owner, created.ID, plan, fieldIDs, &result); err != nil {
		return result, partialFailure(created.ID, err)
	}

	return result, nil
}

// partialFailure names the list that a failed import left behind: it has to be archived before a new attempt,
// as the public IDs it already holds would be refused.
func partialFailure(listID string, err error) error {
	return fmt.Errorf("%w (the import created list %s before it stopped: archive it before a new attempt)", err, listID)
}

func (i *Importer) importItems(
	ctx context.Context,
	owner, listID string,
	plan []productivity.Item,
	fieldIDs map[string]string,
	result *Result,
) error {
	ids := make(map[string]string, len(plan))
	archived := []productivity.Item{}

	for _, source := range plan {
		item := source
		item.ParentID = ids[source.ParentID]
		item.Fields = remapFields(source.Fields, fieldIDs)
		item.ArchivedAt, item.Assignees = nil, nil

		created, err := i.organization.CreateImportedItem(ctx, owner, listID, item)
		if err != nil {
			return fmt.Errorf("item %s: %w", source.PublicID, err)
		}

		ids[source.ID] = created.ID
		result.Items++

		if source.IsArchived() {
			archived = append(archived, created)
		}
	}

	// Parents are archived last, so children could attach to them first.
	for _, item := range archived {
		if _, err := i.organization.ArchiveItem(ctx, owner, item.ID, item.Version, false); err != nil {
			return fmt.Errorf("archive item %s: %w", item.PublicID, err)
		}
	}

	if hasAssignees(plan) {
		result.Warnings = append(result.Warnings, "item assignees were not imported")
	}

	return nil
}

func remapFields(
	fields map[string]productivity.CustomValue,
	fieldIDs map[string]string,
) map[string]productivity.CustomValue {
	if len(fields) == 0 {
		return nil
	}

	result := make(map[string]productivity.CustomValue, len(fields))

	for id, value := range fields {
		if next, exists := fieldIDs[id]; exists {
			id = next
		}

		result[id] = value
	}

	return result
}

// standardFieldKind tells whether id is the standard priority or tags field of a list, and which one.
func standardFieldKind(id string) (kind string, standard bool) {
	for _, kind = range []string{"priority", "tags"} {
		if strings.HasPrefix(id, "standard:"+kind+":") {
			return kind, true
		}
	}

	return "", false
}

func hasAssignees(items []productivity.Item) bool {
	for _, item := range items {
		if len(item.Assignees) > 0 {
			return true
		}
	}

	return false
}

// place finds or creates the space and folder by name.
func (i *Importer) place(ctx context.Context, owner string, bundle Bundle) (spaceID, folderID string, err error) {
	if bundle.Space == nil {
		return "", "", nil
	}

	spaces, err := i.organization.ListSpaces(ctx, owner, productivity.OrganizationFilter{})
	if err != nil {
		return "", "", err
	}

	for _, space := range spaces {
		if space.Name == bundle.Space.Name && !space.IsArchived() {
			spaceID = space.ID
		}
	}

	if spaceID == "" {
		space := *bundle.Space
		space.ArchivedAt = nil

		created, createErr := i.organization.CreateSpace(ctx, owner, space)
		if createErr != nil {
			return "", "", createErr
		}

		spaceID = created.ID
	}

	if bundle.Folder == nil {
		return spaceID, "", nil
	}

	folders, err := i.organization.ListFolders(ctx, owner, productivity.OrganizationFilter{})
	if err != nil {
		return "", "", err
	}

	for _, folder := range folders {
		if folder.SpaceID == spaceID && folder.Name == bundle.Folder.Name && !folder.IsArchived() {
			return spaceID, folder.ID, nil
		}
	}

	folder := *bundle.Folder
	folder.SpaceID, folder.ArchivedAt = spaceID, nil

	created, err := i.organization.CreateFolder(ctx, owner, folder)
	if err != nil {
		return "", "", err
	}

	return spaceID, created.ID, nil
}

// importTypes adds the task types the space does not have yet. A failure is a
// warning: the items keep their type name either way.
func (i *Importer) importTypes(ctx context.Context, owner, spaceID string, bundle Bundle, result *Result) {
	if i.configuration == nil || len(bundle.Types) == 0 {
		return
	}

	existing, err := i.configuration.ListTaskTypes(ctx, owner, spaceID, nil)
	if err != nil {
		result.Warnings = append(result.Warnings, "task types were not imported: "+err.Error())

		return
	}

	known := map[string]bool{}
	for _, taskType := range existing {
		known[taskType.Name] = true
	}

	for _, taskType := range bundle.Types {
		if known[taskType.Name] || taskType.IsArchived() {
			continue
		}

		taskType.OwnerID, taskType.WorkspaceID, taskType.DefaultForLists = owner, spaceID, false

		if _, err = i.configuration.CreateTaskType(ctx, taskType); err != nil {
			result.Warnings = append(
				result.Warnings,
				fmt.Sprintf("task type %q was not imported: %v", taskType.Name, err),
			)

			continue
		}

		result.Types++
	}
}

// ensurePrefixes creates the prefixes of the list and of every public ID, since
// an item number is only valid inside a known prefix.
func (i *Importer) ensurePrefixes(ctx context.Context, owner string, bundle Bundle) error {
	known, err := i.organization.ListItemPrefixes(ctx, owner)
	if err != nil {
		return err
	}

	have := make(map[string]bool, len(known))
	for _, prefix := range known {
		have[prefix] = true
	}

	wanted := []string{bundle.List.ItemPrefix}
	for _, item := range bundle.Items {
		wanted = append(wanted, productivity.PublicIDPrefix(item.PublicID))
	}

	for _, prefix := range wanted {
		if have[prefix] {
			continue
		}

		if err = i.organization.CreateItemPrefix(ctx, owner, prefix); err != nil {
			return err
		}

		have[prefix] = true
	}

	return nil
}
