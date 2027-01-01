package starter

import (
	"context"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// InstallAction tells what happened to one default of a list.
type InstallAction struct {
	Resource string `json:"resource"`
	ID       string `json:"id,omitempty"`
	Action   string `json:"action"`
	Detail   string `json:"detail,omitempty"`
}

// InstallReport lists the defaults that were created or already there.
type InstallReport struct {
	WorkspaceID string          `json:"workspaceId"`
	ListID      string          `json:"listId"`
	Actions     []InstallAction `json:"actions"`
}

// InstallListDefaults completes a list with a task type, a template, statuses,
// views and a command. Whatever exists already is preserved.
func (s *Service) InstallListDefaults(ctx context.Context, owner, workspaceID, listID string) (InstallReport, error) {
	var report InstallReport

	err := s.repository.Update(ctx, owner, func(ctx context.Context, state State) (State, error) {
		var err error

		report, err = s.installListDefaults(ctx, owner, workspaceID, listID)

		return state, err
	})
	if err != nil {
		return InstallReport{}, err
	}

	return report, nil
}

func (s *Service) installListDefaults(ctx context.Context, owner, workspaceID, listID string) (InstallReport, error) {
	list, err := s.organization.GetList(ctx, owner, listID)
	if err != nil {
		return InstallReport{}, err
	}

	if workspaceID == "" || list.SpaceID != workspaceID {
		return InstallReport{}, message.ListInOtherSpace.As(domain.ErrInvalid)
	}

	report := InstallReport{WorkspaceID: workspaceID, ListID: listID, Actions: []InstallAction{}}

	task, err := s.installTaskConfiguration(ctx, owner, workspaceID, &report)
	if err != nil {
		return InstallReport{}, err
	}

	if list, err = s.installListFieldsAndStatuses(ctx, owner, listID, list, task, &report); err != nil {
		return InstallReport{}, err
	}

	err = s.installViewsAndCommand(ctx, owner, listID, list, task, &report)

	return report, err
}

const (
	installTaskName           = "Task"
	installTemplateName       = "Simple task"
	installNotesName          = "Notes"
	installTaskTypeOrigin     = "house:task-type:default:v1"
	installItemTemplateOrigin = "house:item-template:default:v1"
	installCreated            = "created"
	installPreserved          = "preserved"
	installCommands           = "commands"
)

func (s *Service) installTaskConfiguration(
	ctx context.Context,
	owner, workspaceID string,
	report *InstallReport,
) (productivity.TaskType, error) {
	taskTypes, err := s.configuration.ListTaskTypes(ctx, owner, workspaceID, nil)
	if err != nil {
		return productivity.TaskType{}, err
	}

	var task productivity.TaskType

	for _, candidate := range taskTypes {
		if candidate.Provenance == installTaskTypeOrigin || candidate.DefaultForLists ||
			nameTaken(candidate.Name, installTaskName) {
			task = candidate
			report.Actions = append(
				report.Actions,
				InstallAction{Resource: "taskType", ID: task.ID, Action: installPreserved},
			)

			break
		}
	}

	if task.ID == "" {
		task, err = s.configuration.CreateTaskType(ctx, productivity.TaskType{
			OwnerID: owner, WorkspaceID: workspaceID, Name: installTaskName,
			SingularName: installTaskName, PluralName: "Tasks", Icon: "check",
			Color: "slate", Order: 0, Statuses: defaultStatusNames(),
			Fields:          []string{installNotesName},
			DefaultForLists: true, Active: true, Provenance: installTaskTypeOrigin,
		})
		if err != nil {
			return productivity.TaskType{}, err
		}

		report.Actions = append(
			report.Actions,
			InstallAction{Resource: "taskType", ID: task.ID, Action: installCreated},
		)
	}

	// An intentionally archived default remains archived. Do not recreate
	// dependent templates or commands that would point at an unusable type.
	if task.IsArchived() {
		return task, nil
	}

	templates, err := s.configuration.ListItemTemplates(ctx, owner, workspaceID, nil)
	if err != nil {
		return productivity.TaskType{}, err
	}

	templateExists := false

	for _, template := range templates {
		if (template.Provenance == installItemTemplateOrigin || nameTaken(template.Name, installTemplateName)) &&
			!template.IsArchived() {
			templateExists = true

			report.Actions = append(
				report.Actions,
				InstallAction{Resource: "itemTemplate", ID: template.ID, Action: installPreserved},
			)

			break
		}
	}

	if !templateExists {
		template, createErr := s.configuration.CreateItemTemplate(ctx, productivity.ItemTemplate{
			OwnerID: owner, WorkspaceID: workspaceID, Name: installTemplateName,
			ItemType: task.Name, DefaultStatus: defaultStatusNames()[0], Provenance: installItemTemplateOrigin,
			Fields: []productivity.FieldDefinition{{Name: installNotesName, Type: productivity.FieldText}},
		})
		if createErr != nil {
			return productivity.TaskType{}, createErr
		}

		report.Actions = append(
			report.Actions,
			InstallAction{Resource: "itemTemplate", ID: template.ID, Action: installCreated},
		)
	}

	return task, nil
}

func (s *Service) installListFieldsAndStatuses(
	ctx context.Context,
	owner, listID string,
	list productivity.OrganizationList,
	task productivity.TaskType,
	report *InstallReport,
) (productivity.OrganizationList, error) {
	fields, err := s.organization.ListFields(
		ctx,
		owner,
		listID,
		productivity.OrganizationFilter{Archived: new(false)},
	)
	if err != nil {
		return list, err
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
				InstallAction{Resource: "field", Action: installPreserved, Detail: name},
			)

			continue
		}

		created, createErr := s.organization.CreateField(ctx, owner, listID, productivity.FieldDefinition{
			Name: name, Type: productivity.FieldText,
		})
		if createErr != nil {
			return list, createErr
		}

		fieldNames[name] = true
		report.Actions = append(
			report.Actions,
			InstallAction{Resource: "field", ID: created.ID, Action: installCreated, Detail: name},
		)
	}

	if len(list.Statuses) == 0 {
		list.Statuses = installedStatuses(task.Statuses)

		list, err = s.organization.UpdateList(ctx, list)
		if err != nil {
			return list, err
		}

		report.Actions = append(
			report.Actions,
			InstallAction{Resource: "statuses", ID: list.ID, Action: installCreated},
		)
	} else {
		report.Actions = append(
			report.Actions,
			InstallAction{Resource: "statuses", ID: list.ID, Action: installPreserved},
		)
	}

	return list, nil
}

func (s *Service) installViewsAndCommand(
	ctx context.Context,
	owner, listID string,
	list productivity.OrganizationList,
	task productivity.TaskType,
	report *InstallReport,
) error {
	views, err := s.views.ListViews(ctx, owner, productivity.Filter{})
	if err != nil {
		return err
	}

	existingIDs := make(map[string]bool, len(views))
	for _, view := range views {
		existingIDs[view.ID] = true
	}

	ensuredViews, err := s.views.EnsureStandardViews(ctx, owner, listID)
	if err != nil {
		return err
	}

	for _, view := range ensuredViews {
		action := installCreated
		if existingIDs[view.ID] {
			action = installPreserved
		}

		report.Actions = append(report.Actions, InstallAction{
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
				InstallAction{
					Resource: installCommands,
					ID:       list.ID,
					Action:   installPreserved,
					Detail:   "archived type",
				},
			)

			return nil
		}

		list.Commands = append(list.Commands, productivity.ListCommand{
			ID: "create-task", Label: "New task", Kind: "create-item", ItemType: task.Name,
		})

		list, err = s.organization.UpdateList(ctx, list)
		if err != nil {
			return err
		}

		report.Actions = append(
			report.Actions,
			InstallAction{Resource: installCommands, ID: list.ID, Action: installCreated},
		)
	} else {
		report.Actions = append(
			report.Actions,
			InstallAction{Resource: installCommands, ID: list.ID, Action: installPreserved},
		)
	}

	return nil
}

// nameTaken avoids a second default next to an element that already has its
// name, or the name that earlier releases gave to the same default.
func nameTaken(existing, name string) bool {
	previous := map[string]string{installTaskName: "Tâche", installTemplateName: "Tâche simple"}

	return existing == name || existing == previous[name]
}

func defaultStatusNames() []string {
	names := []string{}
	for _, status := range productivity.DefaultStatuses() {
		names = append(names, status.Name)
	}

	return names
}

// installedStatuses builds the workflow of a list from the status names of a
// task type. A type only holds names: they are all active, and a closing column
// is added after them.
func installedStatuses(names []string) []productivity.ListStatus {
	defaults := productivity.DefaultStatuses()
	if len(names) == 0 || slices.Equal(names, defaultStatusNames()) {
		return defaults
	}

	closing := defaults[len(defaults)-1]
	statuses := make([]productivity.ListStatus, 0, len(names)+1)

	for _, name := range names {
		if !strings.EqualFold(name, closing.Name) {
			statuses = append(statuses, productivity.ListStatus{Name: name, Group: productivity.StatusActive})
		}
	}

	return append(statuses, productivity.ListStatus{Name: closing.Name, Group: closing.Group})
}
