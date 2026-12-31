package api

import (
	"context"
	"time"

	"girdra.dev/girdra/internal/productivity"
)

type configurationListInput struct {
	WorkspaceID string `query:"workspaceId"`
	Archived    string `query:"archived"    enum:"true,false"`
}
type taskTypeCreateInput struct {
	Body struct {
		WorkspaceID     string   `json:"workspaceId"`
		Name            string   `json:"name"`
		SingularName    string   `json:"singularName,omitempty"`
		PluralName      string   `json:"pluralName,omitempty"`
		Icon            string   `json:"icon,omitempty"`
		Description     string   `json:"description,omitempty"`
		Color           string   `json:"color,omitempty"`
		Order           int      `json:"order,omitempty"`
		Statuses        []string `json:"statuses,omitempty"`
		Fields          []string `json:"fields,omitempty"`
		DefaultForLists bool     `json:"defaultForLists,omitempty"`
		Active          bool     `json:"active"`
	}
}
type taskTypeUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		WorkspaceID     string   `json:"workspaceId"`
		Name            string   `json:"name"`
		SingularName    string   `json:"singularName,omitempty"`
		PluralName      string   `json:"pluralName,omitempty"`
		Icon            string   `json:"icon,omitempty"`
		Description     string   `json:"description,omitempty"`
		Color           string   `json:"color,omitempty"`
		Order           int      `json:"order,omitempty"`
		Statuses        []string `json:"statuses,omitempty"`
		Fields          []string `json:"fields,omitempty"`
		DefaultForLists bool     `json:"defaultForLists,omitempty"`
		Active          bool     `json:"active"`
		Version         uint64   `json:"version"`
	}
}
type taskTypeReplacementInput struct {
	ID   string `path:"id"`
	Body struct {
		TargetTypeID string `json:"targetTypeId"`
		Version      uint64 `json:"version"`
	}
}
type baseTaskTypeReplacementInput struct {
	Body struct {
		WorkspaceID  string `json:"workspaceId"`
		TargetTypeID string `json:"targetTypeId"`
		Version      uint64 `json:"version"`
	}
}
type templateCreateInput struct {
	Body struct {
		WorkspaceID         string                     `json:"workspaceId"`
		Name                string                     `json:"name"`
		ItemType            string                     `json:"itemType"`
		Description         string                     `json:"description,omitempty"`
		Body                string                     `json:"body,omitempty"`
		DefaultStatus       string                     `json:"defaultStatus,omitempty"`
		Fields              []templateFieldBody        `json:"fields,omitempty"`
		Relations           []productivity.ResourceRef `json:"relations,omitempty"`
		RecurrenceFrequency string                     `json:"recurrenceFrequency,omitempty"`
		RecurrenceInterval  int                        `json:"recurrenceInterval,omitempty"`
		Checklists          []productivity.Checklist   `json:"checklists,omitempty"`
	}
}
type templateUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		WorkspaceID         string                     `json:"workspaceId"`
		Name                string                     `json:"name"`
		ItemType            string                     `json:"itemType"`
		Description         string                     `json:"description,omitempty"`
		Body                string                     `json:"body,omitempty"`
		DefaultStatus       string                     `json:"defaultStatus,omitempty"`
		Fields              []templateFieldBody        `json:"fields,omitempty"`
		Relations           []productivity.ResourceRef `json:"relations,omitempty"`
		RecurrenceFrequency string                     `json:"recurrenceFrequency,omitempty"`
		RecurrenceInterval  int                        `json:"recurrenceInterval,omitempty"`
		Checklists          []productivity.Checklist   `json:"checklists,omitempty" doc:"Absent pour conserver les checklists ; liste vide pour les retirer."`
		Version             uint64                     `json:"version"`
	}
}
type (
	configurationOutput[T any] struct{ Body T }
	taskTypeResponse           struct {
		ID              string     `json:"id"`
		OwnerID         string     `json:"ownerId"`
		WorkspaceID     string     `json:"workspaceId"`
		Name            string     `json:"name"`
		SingularName    string     `json:"singularName"`
		PluralName      string     `json:"pluralName"`
		Icon            string     `json:"icon,omitempty"`
		Description     string     `json:"description,omitempty"`
		Order           int        `json:"order"`
		Color           string     `json:"color,omitempty"`
		Statuses        []string   `json:"statuses"`
		Fields          []string   `json:"fields"`
		DefaultForLists bool       `json:"defaultForLists"`
		Active          bool       `json:"active"`
		Version         uint64     `json:"version"`
		ArchivedAt      *time.Time `json:"archivedAt,omitempty"`
		CreatedAt       time.Time  `json:"createdAt"`
		UpdatedAt       time.Time  `json:"updatedAt"`
	}
)

type itemTemplateResponse struct {
	ID                  string                     `json:"id"`
	OwnerID             string                     `json:"ownerId"`
	WorkspaceID         string                     `json:"workspaceId"`
	Name                string                     `json:"name"`
	ItemType            string                     `json:"itemType"`
	Description         string                     `json:"description"`
	Body                string                     `json:"body"`
	DefaultStatus       string                     `json:"defaultStatus"`
	Fields              []templateFieldBody        `json:"fields"`
	Relations           []productivity.ResourceRef `json:"relations"`
	RecurrenceFrequency string                     `json:"recurrenceFrequency,omitempty"`
	RecurrenceInterval  int                        `json:"recurrenceInterval,omitempty"`
	Checklists          []productivity.Checklist   `json:"checklists,omitempty"`
	Version             uint64                     `json:"version"`
	Provenance          string                     `json:"provenance,omitempty"`
	ArchivedAt          *time.Time                 `json:"archivedAt,omitempty"`
	CreatedAt           time.Time                  `json:"createdAt"`
	UpdatedAt           time.Time                  `json:"updatedAt"`
}

func taskTypeResponseFrom(v productivity.TaskType) taskTypeResponse {
	return taskTypeResponse{
		ID:              v.ID,
		OwnerID:         v.OwnerID,
		WorkspaceID:     v.WorkspaceID,
		Name:            v.Name,
		SingularName:    v.SingularName,
		PluralName:      v.PluralName,
		Icon:            v.Icon,
		Description:     v.Description,
		Order:           v.Order,
		Color:           v.Color,
		Statuses:        append([]string{}, v.Statuses...),
		Fields:          append([]string{}, v.Fields...),
		DefaultForLists: v.DefaultForLists,
		Active:          v.Active,
		Version:         v.Version,
		ArchivedAt:      v.ArchivedAt,
		CreatedAt:       v.CreatedAt,
		UpdatedAt:       v.UpdatedAt,
	}
}

func itemTemplateResponseFrom(v productivity.ItemTemplate) itemTemplateResponse {
	return itemTemplateResponse{
		ID:                  v.ID,
		OwnerID:             v.OwnerID,
		WorkspaceID:         v.WorkspaceID,
		Name:                v.Name,
		ItemType:            v.ItemType,
		Description:         v.Description,
		Body:                v.Body,
		DefaultStatus:       v.DefaultStatus,
		Fields:              templateFieldsFrom(v.Fields),
		Relations:           v.Relations,
		RecurrenceFrequency: v.RecurrenceFrequency,
		RecurrenceInterval:  v.RecurrenceInterval,
		Checklists:          v.Checklists,
		Version:             v.Version,
		Provenance:          v.Provenance,
		ArchivedAt:          v.ArchivedAt,
		CreatedAt:           v.CreatedAt,
		UpdatedAt:           v.UpdatedAt,
	}
}

// templateFieldBody is the lean view of a field a template expects: the real field is created in
// the list that installs the template, so identity and list are not part of the contract.
type templateFieldBody struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Order   int      `json:"order"`
	Options []string `json:"options"`
}

func templateFieldsFrom(fields []productivity.FieldDefinition) []templateFieldBody {
	out := make([]templateFieldBody, len(fields))
	for i, field := range fields {
		options := field.Options
		if options == nil {
			options = []string{}
		}

		out[i] = templateFieldBody{
			Name: field.Name, Type: string(field.Type), Order: field.Order, Options: options,
		}
	}

	return out
}

func templateFieldDefinitions(owner string, fields []templateFieldBody) []productivity.FieldDefinition {
	out := make([]productivity.FieldDefinition, len(fields))
	for i, field := range fields {
		out[i] = productivity.FieldDefinition{
			OwnerID: owner, Name: field.Name, Type: productivity.FieldType(field.Type),
			Order: field.Order, Options: field.Options,
		}
	}

	return out
}

type duplicateConfigurationInput struct {
	ID   string `path:"id"`
	Body struct {
		Name        string `json:"name,omitempty"`
		WorkspaceID string `json:"workspaceId"`
	}
}

func (h *Handler) listTaskTypes(
	ctx context.Context,
	in *configurationListInput,
) (*configurationOutput[[]taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	a, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.ListTaskTypes(ctx, o, in.WorkspaceID, a)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]taskTypeResponse, len(v))
	for i := range v {
		out[i] = taskTypeResponseFrom(v[i])
	}

	return &configurationOutput[[]taskTypeResponse]{out}, nil
}

func (h *Handler) getTaskType(ctx context.Context, in *idInput) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.GetTaskType(ctx, o, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) createTaskType(
	ctx context.Context,
	in *taskTypeCreateInput,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.productivityConfiguration.CreateTaskType(
		ctx,
		productivity.TaskType{
			OwnerID:         o,
			WorkspaceID:     b.WorkspaceID,
			Name:            b.Name,
			SingularName:    b.SingularName,
			PluralName:      b.PluralName,
			Icon:            b.Icon,
			Description:     b.Description,
			Color:           b.Color,
			Order:           b.Order,
			Statuses:        b.Statuses,
			Fields:          b.Fields,
			DefaultForLists: b.DefaultForLists,
			Active:          b.Active,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) updateTaskType(
	ctx context.Context,
	in *taskTypeUpdateInput,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.productivityConfiguration.UpdateTaskType(
		ctx,
		productivity.TaskType{
			ID:              in.ID,
			OwnerID:         o,
			WorkspaceID:     b.WorkspaceID,
			Name:            b.Name,
			SingularName:    b.SingularName,
			PluralName:      b.PluralName,
			Icon:            b.Icon,
			Description:     b.Description,
			Color:           b.Color,
			Order:           b.Order,
			Statuses:        b.Statuses,
			Fields:          b.Fields,
			DefaultForLists: b.DefaultForLists,
			Active:          b.Active,
			Version:         b.Version,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) archiveTaskType(
	ctx context.Context,
	in *versionInput,
) (*configurationOutput[taskTypeResponse], error) {
	return h.setTaskTypeArchived(ctx, in, true)
}

func (h *Handler) restoreTaskType(
	ctx context.Context,
	in *versionInput,
) (*configurationOutput[taskTypeResponse], error) {
	return h.setTaskTypeArchived(ctx, in, false)
}

func (h *Handler) setTaskTypeArchived(
	ctx context.Context,
	in *versionInput,
	archived bool,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.SetTaskTypeArchived(ctx, o, in.ID, in.Body.Version, archived)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) replaceAndArchiveTaskType(
	ctx context.Context,
	in *taskTypeReplacementInput,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.ReplaceAndArchiveTaskType(
		ctx,
		o,
		in.ID,
		in.Body.TargetTypeID,
		in.Body.Version,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) replaceBaseTaskType(
	ctx context.Context,
	in *baseTaskTypeReplacementInput,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.ReplaceBaseTaskType(
		ctx, o, in.Body.WorkspaceID, in.Body.TargetTypeID, in.Body.Version,
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) duplicateTaskType(
	ctx context.Context,
	in *duplicateConfigurationInput,
) (*configurationOutput[taskTypeResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	source, err := h.productivityConfiguration.GetTaskType(ctx, o, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	source.ID = ""
	source.Version = 0
	source.Provenance = ""
	source.OwnerID = o

	source.WorkspaceID = in.Body.WorkspaceID
	if in.Body.Name != "" {
		source.Name = in.Body.Name
	}

	v, err := h.productivityConfiguration.CreateTaskType(ctx, source)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[taskTypeResponse]{taskTypeResponseFrom(v)}, nil
}

func (h *Handler) listItemTemplates(
	ctx context.Context,
	in *configurationListInput,
) (*configurationOutput[[]itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	a, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.ListItemTemplates(ctx, o, in.WorkspaceID, a)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]itemTemplateResponse, len(v))
	for i := range v {
		out[i] = itemTemplateResponseFrom(v[i])
	}

	return &configurationOutput[[]itemTemplateResponse]{out}, nil
}

func (h *Handler) getItemTemplate(
	ctx context.Context,
	in *idInput,
) (*configurationOutput[itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.GetItemTemplate(ctx, o, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[itemTemplateResponse]{itemTemplateResponseFrom(v)}, nil
}

func (h *Handler) createItemTemplate(
	ctx context.Context,
	in *templateCreateInput,
) (*configurationOutput[itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.productivityConfiguration.CreateItemTemplate(
		ctx,
		productivity.ItemTemplate{
			OwnerID:             o,
			WorkspaceID:         b.WorkspaceID,
			Name:                b.Name,
			ItemType:            b.ItemType,
			Description:         b.Description,
			Body:                b.Body,
			DefaultStatus:       b.DefaultStatus,
			Fields:              templateFieldDefinitions(o, b.Fields),
			Relations:           b.Relations,
			RecurrenceFrequency: b.RecurrenceFrequency,
			RecurrenceInterval:  b.RecurrenceInterval,
			Checklists:          b.Checklists,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[itemTemplateResponse]{itemTemplateResponseFrom(v)}, nil
}

func (h *Handler) updateItemTemplate(
	ctx context.Context,
	in *templateUpdateInput,
) (*configurationOutput[itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.productivityConfiguration.UpdateItemTemplate(
		ctx,
		productivity.ItemTemplate{
			ID:                  in.ID,
			OwnerID:             o,
			WorkspaceID:         b.WorkspaceID,
			Name:                b.Name,
			ItemType:            b.ItemType,
			Description:         b.Description,
			Body:                b.Body,
			DefaultStatus:       b.DefaultStatus,
			Fields:              templateFieldDefinitions(o, b.Fields),
			Relations:           b.Relations,
			RecurrenceFrequency: b.RecurrenceFrequency,
			RecurrenceInterval:  b.RecurrenceInterval,
			Checklists:          b.Checklists,
			Version:             b.Version,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[itemTemplateResponse]{itemTemplateResponseFrom(v)}, nil
}

func (h *Handler) archiveItemTemplate(
	ctx context.Context,
	in *versionInput,
) (*configurationOutput[itemTemplateResponse], error) {
	return h.setItemTemplateArchived(ctx, in, true)
}

func (h *Handler) restoreItemTemplate(
	ctx context.Context,
	in *versionInput,
) (*configurationOutput[itemTemplateResponse], error) {
	return h.setItemTemplateArchived(ctx, in, false)
}

func (h *Handler) setItemTemplateArchived(
	ctx context.Context,
	in *versionInput,
	archived bool,
) (*configurationOutput[itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.productivityConfiguration.SetItemTemplateArchived(ctx, o, in.ID, in.Body.Version, archived)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[itemTemplateResponse]{itemTemplateResponseFrom(v)}, nil
}

func (h *Handler) duplicateItemTemplate(
	ctx context.Context,
	in *duplicateConfigurationInput,
) (*configurationOutput[itemTemplateResponse], error) {
	o, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	source, err := h.productivityConfiguration.GetItemTemplate(ctx, o, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	source.ID = ""
	source.Version = 0
	source.Provenance = ""
	source.OwnerID = o

	source.WorkspaceID = in.Body.WorkspaceID
	if in.Body.Name != "" {
		source.Name = in.Body.Name
	}

	v, err := h.productivityConfiguration.CreateItemTemplate(ctx, source)
	if err != nil {
		return nil, problem(err)
	}

	return &configurationOutput[itemTemplateResponse]{itemTemplateResponseFrom(v)}, nil
}
