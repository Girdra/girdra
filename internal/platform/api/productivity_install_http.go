package api

import (
	"context"
	"fmt"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/productivity"
)

type productivityInstallInput struct {
	Body struct {
		WorkspaceID string `json:"workspaceId"`
		ListID      string `json:"listId"`
	}
}

type installAction struct {
	Resource string `json:"resource"`
	ID       string `json:"id,omitempty"`
	Action   string `json:"action"`
	Detail   string `json:"detail,omitempty"`
}

type productivityInstallReport struct {
	WorkspaceID string          `json:"workspaceId"`
	ListID      string          `json:"listId"`
	Actions     []installAction `json:"actions"`
}

func (h *Handler) installProductivityDefaults(
	ctx context.Context,
	in *productivityInstallInput,
) (*configurationOutput[productivityInstallReport], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	if h.organization == nil || h.productivity == nil || h.productivityConfiguration == nil {
		return nil, problem(domain.ErrInvalid)
	}

	workspaceID, listID := in.Body.WorkspaceID, in.Body.ListID

	list, err := h.organization.GetList(ctx, owner, listID)
	if err != nil {
		return nil, problem(err)
	}

	if workspaceID == "" || list.SpaceID != workspaceID {
		return nil, problem(fmt.Errorf("%w: la liste n’appartient pas à l’espace indiqué", domain.ErrInvalid))
	}

	report := productivityInstallReport{WorkspaceID: workspaceID, ListID: listID, Actions: []installAction{}}

	reportPtr := &report

	task, err := h.installTaskConfiguration(ctx, owner, workspaceID, reportPtr)
	if err != nil {
		return nil, err
	}

	list, err = h.installListDefaults(ctx, owner, listID, list, task, reportPtr)
	if err != nil {
		return nil, err
	}

	if err := h.installViewsAndCommand(ctx, owner, listID, list, task, reportPtr); err != nil {
		return nil, err
	}

	return &configurationOutput[productivityInstallReport]{report}, nil
}

const (
	installTaskName  = "Tâche"
	installNotesName = "Notes"
	installCreated   = "created"
	installPreserved = "preserved"
	installCommands  = "commands"
)

func (h *Handler) installTaskConfiguration(
	ctx context.Context,
	owner, workspaceID string,
	report *productivityInstallReport,
) (productivity.TaskType, error) {
	taskTypes, err := h.productivityConfiguration.ListTaskTypes(ctx, owner, workspaceID, nil)
	if err != nil {
		return productivity.TaskType{}, problem(err)
	}

	var task productivity.TaskType

	for _, candidate := range taskTypes {
		if candidate.Provenance == "house:task-type:default:v1" ||
			candidate.Name == installTaskName ||
			candidate.DefaultForLists {
			task = candidate
			report.Actions = append(
				report.Actions,
				installAction{Resource: "taskType", ID: task.ID, Action: installPreserved},
			)

			break
		}
	}

	if task.ID == "" {
		task, err = h.productivityConfiguration.CreateTaskType(ctx, productivity.TaskType{
			OwnerID: owner, WorkspaceID: workspaceID, Name: installTaskName,
			SingularName: installTaskName, PluralName: "Tâches", Icon: "check-square",
			Color: "#64748b", Order: 0, Statuses: []string{"À faire", "En cours", "Terminé"},
			Fields:          []string{installNotesName},
			DefaultForLists: true, Active: true, Provenance: "house:task-type:default:v1",
		})
		if err != nil {
			return productivity.TaskType{}, problem(err)
		}

		report.Actions = append(
			report.Actions,
			installAction{Resource: "taskType", ID: task.ID, Action: installCreated},
		)
	}

	// An intentionally archived default remains archived. Do not recreate
	// dependent templates or commands that would point at an unusable type.
	if task.IsArchived() {
		return task, nil
	}

	templates, err := h.productivityConfiguration.ListItemTemplates(ctx, owner, workspaceID, nil)
	if err != nil {
		return productivity.TaskType{}, problem(err)
	}

	templateExists := false

	for _, template := range templates {
		if (template.Provenance == "house:item-template:default:v1" || template.Name == "Tâche simple") &&
			!template.IsArchived() {
			templateExists = true

			report.Actions = append(
				report.Actions,
				installAction{Resource: "itemTemplate", ID: template.ID, Action: installPreserved},
			)

			break
		}
	}

	if !templateExists {
		template, createErr := h.productivityConfiguration.CreateItemTemplate(ctx, productivity.ItemTemplate{
			OwnerID: owner, WorkspaceID: workspaceID, Name: "Tâche simple",
			ItemType: task.ID, DefaultStatus: "À faire", Provenance: "house:item-template:default:v1",
			Fields: []productivity.FieldDefinition{{Name: installNotesName, Type: productivity.FieldText}},
		})
		if createErr != nil {
			return productivity.TaskType{}, problem(createErr)
		}

		report.Actions = append(
			report.Actions,
			installAction{Resource: "itemTemplate", ID: template.ID, Action: installCreated},
		)
	}

	return task, nil
}

func (h *Handler) installListDefaults(
	ctx context.Context,
	owner, listID string,
	list productivity.OrganizationList,
	task productivity.TaskType,
	report *productivityInstallReport,
) (productivity.OrganizationList, error) {
	fields, err := h.organization.ListFields(
		ctx,
		owner,
		listID,
		productivity.OrganizationFilter{Archived: boolValue(false)},
	)
	if err != nil {
		return list, problem(err)
	}

	fieldNames := make(map[string]bool, len(fields))
	for _, field := range fields {
		fieldNames[field.Name] = true
	}

	taskFields := task.Fields
	if len(taskFields) == 0 {
		taskFields = []string{installNotesName}
	}

	for _, name := range taskFields {
		if fieldNames[name] {
			report.Actions = append(
				report.Actions,
				installAction{Resource: "field", Action: installPreserved, Detail: name},
			)

			continue
		}

		created, createErr := h.organization.CreateField(ctx, owner, listID, productivity.FieldDefinition{
			Name: name, Type: productivity.FieldText,
		})
		if createErr != nil {
			return list, problem(createErr)
		}

		fieldNames[name] = true
		report.Actions = append(
			report.Actions,
			installAction{Resource: "field", ID: created.ID, Action: installCreated, Detail: name},
		)
	}

	if len(list.Statuses) == 0 {
		for _, status := range task.Statuses {
			list.Statuses = append(
				list.Statuses,
				productivity.ListStatus{Name: status, Group: productivity.StatusActive},
			)
		}

		if len(list.Statuses) == 0 {
			list.Statuses = productivity.DefaultStatuses()
		} else {
			// Existing workflows keep their last active column. The new
			// closed column is appended instead of silently moving existing
			// tasks into it.
			list.Statuses = append(
				list.Statuses,
				productivity.ListStatus{Name: "Clôturé", Group: productivity.StatusClosed},
			)
		}

		list, err = h.organization.UpdateList(ctx, list)
		if err != nil {
			return list, problem(err)
		}

		report.Actions = append(
			report.Actions,
			installAction{Resource: "statuses", ID: list.ID, Action: installCreated},
		)
	} else {
		report.Actions = append(
			report.Actions,
			installAction{Resource: "statuses", ID: list.ID, Action: installPreserved},
		)
	}

	return list, nil
}

func (h *Handler) installViewsAndCommand(
	ctx context.Context,
	owner, listID string,
	list productivity.OrganizationList,
	task productivity.TaskType,
	report *productivityInstallReport,
) error {
	views, err := h.productivity.ListViews(ctx, owner, productivity.Filter{})
	if err != nil {
		return problem(err)
	}

	existingIDs := make(map[string]bool, len(views))
	for _, view := range views {
		existingIDs[view.ID] = true
	}

	ensuredViews, err := h.productivity.EnsureStandardViews(ctx, owner, listID)
	if err != nil {
		return problem(err)
	}

	for _, view := range ensuredViews {
		action := installCreated
		if existingIDs[view.ID] {
			action = installPreserved
		}

		report.Actions = append(report.Actions, installAction{
			Resource: "view", ID: view.ID, Action: action, Detail: view.Name,
		})
	}

	hasDefaultCommand := false

	for _, command := range list.Commands {
		if command.ID == "create-task" {
			hasDefaultCommand = true

			break
		}
	}

	if !hasDefaultCommand {
		if task.IsArchived() {
			report.Actions = append(
				report.Actions,
				installAction{Resource: installCommands, ID: list.ID, Action: installPreserved, Detail: "type archivé"},
			)

			return nil
		}

		list.Commands = append(list.Commands, productivity.ListCommand{
			ID: "create-task", Label: "Nouvelle tâche", Kind: "create-item", ItemType: task.ID,
		})

		list, err = h.organization.UpdateList(ctx, list)
		if err != nil {
			return problem(err)
		}

		report.Actions = append(
			report.Actions,
			installAction{Resource: installCommands, ID: list.ID, Action: installCreated},
		)
	} else {
		report.Actions = append(
			report.Actions,
			installAction{Resource: installCommands, ID: list.ID, Action: installPreserved},
		)
	}

	return nil
}

func boolValue(value bool) *bool { return &value }
