package mongo

import (
	"context"
	"sort"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/workflow"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type taskTypeRetirementWrites struct {
	items     []productivity.Item
	lists     []productivity.OrganizationList
	templates []productivity.ItemTemplate
	views     []productivity.SavedView
	workflows []workflow.Workflow
	taskTypes []productivity.TaskType
}

func (r *ProductivityRepository) ReplaceTaskTypeReferences(
	ctx context.Context,
	source, target productivity.TaskType,
	now time.Time,
) (productivity.TaskType, error) {
	if source.OwnerID == "" || source.WorkspaceID == "" || source.ID == target.ID ||
		source.Version == 0 || target.Version == 0 || now.IsZero() {
		return productivity.TaskType{}, domain.ErrInvalid
	}

	currentSource, err := r.GetTaskType(ctx, source.OwnerID, source.ID)
	if err != nil {
		return productivity.TaskType{}, err
	}

	currentTarget, err := r.GetTaskType(ctx, source.OwnerID, target.ID)
	if err != nil {
		return productivity.TaskType{}, err
	}

	if currentSource.Version != source.Version || currentTarget.Version != target.Version ||
		currentSource.IsArchived() || currentTarget.IsArchived() || !currentTarget.Active ||
		currentSource.WorkspaceID != currentTarget.WorkspaceID {
		return productivity.TaskType{}, domain.ErrConflict
	}

	writes, mutations, err := r.collectTaskTypeReferenceWrites(
		ctx, source.OwnerID, source.WorkspaceID, source.Name, target.Name, now,
	)
	if err != nil {
		return productivity.TaskType{}, err
	}

	currentSource.Archive = domain.Archive{ArchivedAt: &now}
	currentSource.Version++
	currentSource.UpdatedAt = now
	mutations = append(mutations, syncMutation{
		entity: "task_type", entityID: currentSource.ID, version: currentSource.Version, operation: "updated",
	})

	if currentSource.DefaultForLists {
		currentSource.DefaultForLists = false
		if !currentTarget.DefaultForLists {
			currentTarget.DefaultForLists = true
			currentTarget.Version++
			currentTarget.UpdatedAt = now
			mutations = append(mutations, syncMutation{
				entity: "task_type", entityID: currentTarget.ID, version: currentTarget.Version, operation: "updated",
			})
		}
	}

	err = r.commitTaskTypeRetirement(ctx, source.OwnerID, source.WorkspaceID, mutations, writes,
		currentSource, currentTarget, target.Version, now)
	if err != nil {
		return productivity.TaskType{}, err
	}

	return currentSource, nil
}

func (r *ProductivityRepository) ReplaceBaseTaskTypeReferences(
	ctx context.Context,
	owner, workspaceID string,
	target productivity.TaskType,
	now time.Time,
) (productivity.TaskType, error) {
	if owner == "" || workspaceID == "" || target.ID == "" || target.Version == 0 || now.IsZero() {
		return productivity.TaskType{}, domain.ErrInvalid
	}

	currentTarget, err := r.GetTaskType(ctx, owner, target.ID)
	if err != nil {
		return productivity.TaskType{}, err
	}

	if currentTarget.Version != target.Version || currentTarget.WorkspaceID != workspaceID ||
		currentTarget.IsArchived() || !currentTarget.Active {
		return productivity.TaskType{}, domain.ErrConflict
	}

	taskTypes, err := r.ListTaskTypes(ctx, owner, workspaceID, nil)
	if err != nil {
		return productivity.TaskType{}, err
	}

	for _, taskType := range taskTypes {
		if taskType.Name == productivity.BaseTaskTypeName {
			return productivity.TaskType{}, domain.ErrConflict
		}
	}

	writes, mutations, err := r.collectTaskTypeReferenceWrites(
		ctx, owner, workspaceID, productivity.BaseTaskTypeName, currentTarget.Name, now,
	)
	if err != nil {
		return productivity.TaskType{}, err
	}

	updatedTarget := currentTarget

	for _, taskType := range taskTypes {
		if taskType.IsArchived() || !taskType.Active {
			continue
		}

		updated := taskType
		switch {
		case taskType.ID == currentTarget.ID:
			if currentTarget.DefaultForLists {
				continue
			}

			updated = currentTarget
			updated.DefaultForLists = true
		case taskType.DefaultForLists:
			updated.DefaultForLists = false
		default:
			continue
		}

		updated.Version++
		updated.UpdatedAt = now
		writes.taskTypes = append(writes.taskTypes, updated)
		mutations = append(mutations, syncMutation{
			entity: "task_type", entityID: updated.ID, version: updated.Version, operation: "updated",
		})

		if updated.ID == currentTarget.ID {
			updatedTarget = updated
		}
	}

	if len(mutations) == 0 {
		return currentTarget, nil
	}

	_, err = r.syncJournal.MutateMany(ctx, owner, workspaceID, mutations, func(transactionCtx context.Context) error {
		return r.applyTaskTypeReferenceWrites(transactionCtx, writes, now)
	})
	if err != nil {
		return productivity.TaskType{}, err
	}

	if updatedTarget.DefaultForLists && updatedTarget.Version == currentTarget.Version {
		updatedTarget = currentTarget
	}

	return updatedTarget, nil
}

func (r *ProductivityRepository) collectTaskTypeReferenceWrites(
	ctx context.Context,
	owner, workspaceID, sourceName, targetName string,
	now time.Time,
) (taskTypeRetirementWrites, []syncMutation, error) {
	lists, err := r.ListOrganizationLists(ctx, owner, productivity.OrganizationFilter{})
	if err != nil {
		return taskTypeRetirementWrites{}, nil, err
	}

	workspaceLists := make(map[string]productivity.OrganizationList)

	for _, list := range lists {
		if list.OwnerID == owner && list.SpaceID == workspaceID &&
			list.Capability != productivity.ListCapabilityProjected {
			workspaceLists[list.ID] = list
		}
	}

	writes := taskTypeRetirementWrites{}
	mutations := make([]syncMutation, 0)

	listWrites, listMutations, err := r.collectListTaskTypeReferences(
		ctx, owner, sourceName, targetName, now, workspaceLists,
	)
	if err != nil {
		return taskTypeRetirementWrites{}, nil, err
	}

	writes.items = listWrites.items
	writes.lists = listWrites.lists

	mutations = append(mutations, listMutations...)

	writes.templates, listMutations, err = r.collectTemplateTaskTypeReferences(
		ctx, owner, workspaceID, sourceName, targetName, now,
	)
	if err != nil {
		return taskTypeRetirementWrites{}, nil, err
	}

	mutations = append(mutations, listMutations...)

	writes.views, listMutations, err = r.collectSavedViewTaskTypeReferences(
		ctx, owner, workspaceID, sourceName, targetName, now, workspaceLists,
	)
	if err != nil {
		return taskTypeRetirementWrites{}, nil, err
	}

	mutations = append(mutations, listMutations...)

	writes.workflows, listMutations, err = r.collectWorkflowTaskTypeReferences(
		ctx, owner, workspaceID, sourceName, targetName,
	)
	if err != nil {
		return taskTypeRetirementWrites{}, nil, err
	}

	mutations = append(mutations, listMutations...)

	return writes, mutations, nil
}

func (r *ProductivityRepository) commitTaskTypeRetirement(
	ctx context.Context,
	owner, workspaceID string,
	mutations []syncMutation,
	writes taskTypeRetirementWrites,
	source, target productivity.TaskType,
	expectedTargetVersion uint64,
	now time.Time,
) error {
	_, err := r.syncJournal.MutateMany(
		ctx,
		owner,
		workspaceID,
		mutations,
		func(transactionCtx context.Context) error {
			if err := r.applyTaskTypeReferenceWrites(transactionCtx, writes, now); err != nil {
				return err
			}

			if err := replaceTaskTypeDocument(
				transactionCtx, r.taskTypes, source.OwnerID, source.ID, source.Version-1, taskTypeToDocument(source),
			); err != nil {
				return err
			}

			if target.Version != expectedTargetVersion {
				return replaceTaskTypeDocument(
					transactionCtx,
					r.taskTypes,
					target.OwnerID,
					target.ID,
					target.Version-1,
					taskTypeToDocument(target),
				)
			}

			return nil
		},
	)

	return err
}

func (r *ProductivityRepository) applyTaskTypeReferenceWrites(
	ctx context.Context,
	writes taskTypeRetirementWrites,
	now time.Time,
) error {
	if err := r.replaceRetiredItems(ctx, writes.items); err != nil {
		return err
	}

	if err := r.replaceRetiredLists(ctx, writes.lists); err != nil {
		return err
	}

	if err := r.replaceRetiredTemplates(ctx, writes.templates); err != nil {
		return err
	}

	if err := r.replaceRetiredViews(ctx, writes.views); err != nil {
		return err
	}

	if err := r.replaceRetiredWorkflows(ctx, writes.workflows, now); err != nil {
		return err
	}

	for _, taskType := range writes.taskTypes {
		if err := replaceTaskTypeDocument(
			ctx, r.taskTypes, taskType.OwnerID, taskType.ID, taskType.Version-1, taskTypeToDocument(taskType),
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) replaceRetiredItems(ctx context.Context, values []productivity.Item) error {
	for _, item := range values {
		if err := replaceTaskTypeDocument(
			ctx, r.items, item.OwnerID, item.ID, item.Version-1, itemDTO(item),
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) replaceRetiredLists(
	ctx context.Context,
	values []productivity.OrganizationList,
) error {
	for _, list := range values {
		if err := replaceTaskTypeDocument(
			ctx, r.organizationLists, list.OwnerID, list.ID, list.Version-1, organizationListToDTO(list),
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) replaceRetiredTemplates(
	ctx context.Context,
	values []productivity.ItemTemplate,
) error {
	for _, template := range values {
		if err := replaceTaskTypeDocument(
			ctx, r.itemTemplates, template.OwnerID, template.ID, template.Version-1, itemTemplateToDocument(template),
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) replaceRetiredViews(ctx context.Context, values []productivity.SavedView) error {
	for _, view := range values {
		if err := replaceTaskTypeDocument(
			ctx, r.views, view.OwnerID, view.ID, view.Version-1, viewDTO(view),
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) replaceRetiredWorkflows(
	ctx context.Context,
	values []workflow.Workflow,
	now time.Time,
) error {
	for _, value := range values {
		document := workflowToDocument(value)

		document.UpdatedAt = now
		if err := replaceTaskTypeWorkflowDocument(ctx, r.workflows, value, document); err != nil {
			return err
		}
	}

	return nil
}

func (r *ProductivityRepository) collectListTaskTypeReferences(
	ctx context.Context,
	owner, sourceName, targetName string,
	now time.Time,
	lists map[string]productivity.OrganizationList,
) (taskTypeRetirementWrites, []syncMutation, error) {
	listIDs := make([]string, 0, len(lists))
	for id := range lists {
		listIDs = append(listIDs, id)
	}

	sort.Strings(listIDs)

	writes := taskTypeRetirementWrites{}
	mutations := make([]syncMutation, 0)

	for _, id := range listIDs {
		list := lists[id]

		items, err := r.ListItems(ctx, owner, list.ID, productivity.OrganizationFilter{})
		if err != nil {
			return taskTypeRetirementWrites{}, nil, err
		}

		for _, item := range items {
			if item.Type != sourceName {
				continue
			}

			item.Type = targetName
			item.Version++
			item.UpdatedAt = now
			writes.items = append(writes.items, item)
			mutations = append(mutations, syncMutation{
				entity: "item", entityID: item.ID, version: item.Version, operation: "updated",
			})
		}

		updatedList, changed := replaceListCommandTaskType(list, sourceName, targetName)
		if !changed {
			continue
		}

		updatedList.Version++
		updatedList.UpdatedAt = now
		writes.lists = append(writes.lists, updatedList)
		mutations = append(mutations, syncMutation{
			entity: "list", entityID: updatedList.ID, version: updatedList.Version, operation: "updated",
		})
	}

	return writes, mutations, nil
}

func replaceListCommandTaskType(
	list productivity.OrganizationList,
	sourceName, targetName string,
) (productivity.OrganizationList, bool) {
	changed := false

	for index := range list.Commands {
		command := &list.Commands[index]
		if command.Kind != "create-item" || !taskTypeReferenceMatches(command.ItemType, sourceName) {
			continue
		}

		if command.ItemType != targetName {
			command.ItemType = targetName
			changed = true
		}
	}

	return list, changed
}

func taskTypeReferenceMatches(value, sourceName string) bool {
	return value == sourceName ||
		(sourceName == productivity.BaseTaskTypeName && strings.TrimSpace(value) == "")
}

func (r *ProductivityRepository) collectTemplateTaskTypeReferences(
	ctx context.Context,
	owner, workspaceID, sourceName, targetName string,
	now time.Time,
) ([]productivity.ItemTemplate, []syncMutation, error) {
	templates, err := r.ListItemTemplates(ctx, owner, workspaceID, nil)
	if err != nil {
		return nil, nil, err
	}

	updated := make([]productivity.ItemTemplate, 0)
	mutations := make([]syncMutation, 0)

	for _, template := range templates {
		if !taskTypeReferenceMatches(template.ItemType, sourceName) {
			continue
		}

		template.ItemType = targetName
		template.Version++
		template.UpdatedAt = now
		updated = append(updated, template)
		mutations = append(mutations, syncMutation{
			entity: "item_template", entityID: template.ID, version: template.Version, operation: "updated",
		})
	}

	return updated, mutations, nil
}

func (r *ProductivityRepository) collectSavedViewTaskTypeReferences(
	ctx context.Context,
	owner, workspaceID, sourceName, targetName string,
	now time.Time,
	lists map[string]productivity.OrganizationList,
) ([]productivity.SavedView, []syncMutation, error) {
	views, err := r.ListViews(ctx, owner, productivity.Filter{})
	if err != nil {
		return nil, nil, err
	}

	updated := make([]productivity.SavedView, 0)
	mutations := make([]syncMutation, 0)

	for _, view := range views {
		if !savedViewUsesTaskTypeWorkspace(view, workspaceID, lists) ||
			!replaceSavedViewTaskType(view, sourceName, targetName) {
			continue
		}

		view.Version++
		view.UpdatedAt = now
		updated = append(updated, view)
		mutations = append(mutations, syncMutation{
			entity: "view", entityID: view.ID, version: view.Version, operation: "updated",
		})
	}

	return updated, mutations, nil
}

func (r *ProductivityRepository) collectWorkflowTaskTypeReferences(
	ctx context.Context,
	owner, workspaceID, sourceName, targetName string,
) ([]workflow.Workflow, []syncMutation, error) {
	workflows, err := r.listTaskTypeWorkspaceWorkflows(ctx, owner, workspaceID)
	if err != nil {
		return nil, nil, err
	}

	updated := make([]workflow.Workflow, 0)
	mutations := make([]syncMutation, 0)

	for _, value := range workflows {
		if !replaceWorkflowTaskType(value, sourceName, targetName) {
			continue
		}

		value.Version++
		updated = append(updated, value)
		mutations = append(mutations, syncMutation{
			entity: "workflow", entityID: value.ID, version: value.Version, operation: "updated",
		})
	}

	return updated, mutations, nil
}

func (r *ProductivityRepository) listTaskTypeWorkspaceWorkflows(
	ctx context.Context,
	owner, workspaceID string,
) ([]workflow.Workflow, error) {
	cursor, err := r.workflows.Find(ctx, bson.M{"owner_id": owner, "workspace_id": workspaceID})
	if err != nil {
		return nil, err
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []workflowDocument
	if err = cursor.All(ctx, &documents); err != nil {
		return nil, err
	}

	values := make([]workflow.Workflow, len(documents))
	for index := range documents {
		values[index] = documents[index].domain()
	}

	return values, nil
}

func replaceWorkflowTaskType(value workflow.Workflow, source, target string) bool {
	changed := false

	for triggerIndex := range value.Triggers {
		trigger := &value.Triggers[triggerIndex]
		for conditionIndex := range trigger.Conditions {
			condition := &trigger.Conditions[conditionIndex]
			if condition.Field == "type" && condition.Equals == source {
				condition.Equals = target
				changed = true
			}
		}
	}

	for actionIndex := range value.Actions {
		action := &value.Actions[actionIndex]
		for key, parameter := range action.Parameters {
			if key != "type" && key != "itemType" && key != "taskType" {
				continue
			}

			literal, ok := parameter.Literal.(string)
			if ok && parameter.Type == workflow.String && taskTypeReferenceMatches(literal, source) {
				parameter.Literal = target
				action.Parameters[key] = parameter
				changed = true
			}
		}
	}

	return changed
}

func savedViewUsesTaskTypeWorkspace(
	view productivity.SavedView,
	workspaceID string,
	lists map[string]productivity.OrganizationList,
) bool {
	if view.Location != nil && (view.Location.ID == workspaceID || lists[view.Location.ID].ID != "") {
		return true
	}

	if view.Configuration == nil {
		return false
	}

	for _, listID := range view.Configuration.ListIDs {
		if lists[listID].ID != "" {
			return true
		}
	}

	return false
}

func replaceSavedViewTaskType(view productivity.SavedView, source, target string) bool {
	changed := false

	for key, value := range view.Filters {
		if (key == "type" || key == "itemType") && value == source {
			view.Filters[key] = target
			changed = true
		}
	}

	if view.Configuration == nil {
		return changed
	}

	for index := range view.Configuration.Filters {
		filter := &view.Configuration.Filters[index]
		if filter.Field == "type" {
			changed = replaceTypeValues(filter.Values, source, target) || changed
		}
	}

	if view.Configuration.FilterExpression != nil {
		for index := range view.Configuration.FilterExpression.Filters {
			filter := &view.Configuration.FilterExpression.Filters[index]
			if filter.Field == "type" {
				changed = replaceTypeValues(filter.Values, source, target) || changed
			}
		}
	}

	return changed
}

func replaceTypeValues(values []string, source, target string) bool {
	changed := false

	for index, value := range values {
		if value == source {
			values[index] = target
			changed = true
		}
	}

	return changed
}

func replaceTaskTypeDocument(
	ctx context.Context,
	collection *mongo.Collection,
	owner, id string,
	version uint64,
	document any,
) error {
	result, err := collection.ReplaceOne(
		ctx,
		bson.M{"owner_id": owner, "id": id, "version": version},
		document,
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func replaceTaskTypeWorkflowDocument(
	ctx context.Context,
	collection *mongo.Collection,
	value workflow.Workflow,
	document workflowDocument,
) error {
	result, err := collection.ReplaceOne(
		ctx,
		bson.M{
			"owner_id": value.OwnerID, "workspace_id": value.WorkspaceID,
			"id": value.ID, "version": value.Version - 1,
		},
		document,
	)
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}
