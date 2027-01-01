package mcp

import (
	"context"

	"go.girdra.dev/girdra/internal/productivity"
)

type taskTypeCreateMCP struct {
	WorkspaceID     string   `json:"workspaceId"`
	Name            string   `json:"name"`
	SingularName    string   `json:"singularName,omitempty"`
	PluralName      string   `json:"pluralName,omitempty"`
	Icon            string   `json:"icon,omitempty"`
	Description     string   `json:"description,omitempty"`
	Order           int      `json:"order,omitempty"`
	Color           string   `json:"color,omitempty"`
	Statuses        []string `json:"statuses,omitempty"`
	Fields          []string `json:"fields,omitempty"`
	DefaultForLists bool     `json:"defaultForLists,omitempty"`
	Active          bool     `json:"active"`
}
type taskTypeUpdateMCP struct {
	ID string `json:"id"`
	taskTypeCreateMCP
	Version uint64 `json:"version"`
}
type taskTypeRetireMCP struct {
	ID           string `json:"id"`
	TargetTypeID string `json:"targetTypeId"`
	Version      uint64 `json:"version"`
}
type baseTaskTypeReplaceMCP struct {
	WorkspaceID  string `json:"workspaceId"`
	TargetTypeID string `json:"targetTypeId"`
	Version      uint64 `json:"version"`
}
type itemTemplateCreateMCP struct {
	WorkspaceID   string                         `json:"workspaceId"`
	Name          string                         `json:"name"`
	ItemType      string                         `json:"itemType"`
	Description   string                         `json:"description,omitempty"`
	Body          string                         `json:"body,omitempty"`
	DefaultStatus string                         `json:"defaultStatus,omitempty"`
	Fields        []productivity.FieldDefinition `json:"fields,omitempty"`
	Relations     []productivity.ResourceRef     `json:"relations,omitempty"`
	Checklists    []productivity.Checklist       `json:"checklists,omitempty"    jsonschema:"Checklists copied, unchecked, into the items created from the template; in an update, absent keeps them and an empty list removes them."`
}
type itemTemplateUpdateMCP struct {
	ID string `json:"id"`
	itemTemplateCreateMCP
	Version uint64 `json:"version"`
}
type duplicateConfigurationMCP struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name,omitempty"`
}

func (s *Services) productivityConfigurationTools() {
	if s.productivityConfiguration == nil {
		return
	}

	add(s, "girdra_list_task_types", "List the item types of a space.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			WorkspaceID string `json:"workspaceId"`
			Archived    *bool  `json:"archived,omitempty"`
		},
		) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.ListTaskTypes(ctx, o, in.WorkspaceID, in.Archived)
		})
	add(s, "girdra_get_task_type", "Read an item type.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.GetTaskType(ctx, o, in.ID)
		})
	add(s, "girdra_create_task_type", "Create an item type.", "girdra.write", false, false,
		func(ctx context.Context, in taskTypeCreateMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.CreateTaskType(
				ctx,
				productivity.TaskType{
					OwnerID:         o,
					WorkspaceID:     in.WorkspaceID,
					Name:            in.Name,
					SingularName:    in.SingularName,
					PluralName:      in.PluralName,
					Icon:            in.Icon,
					Description:     in.Description,
					Order:           in.Order,
					Color:           in.Color,
					Statuses:        in.Statuses,
					Fields:          in.Fields,
					DefaultForLists: in.DefaultForLists,
					Active:          in.Active,
				},
			)
		})
	add(
		s,
		"girdra_update_task_type",
		"Update an item type with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in taskTypeUpdateMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			v := in.taskTypeCreateMCP

			return s.productivityConfiguration.UpdateTaskType(
				ctx,
				productivity.TaskType{
					ID:              in.ID,
					OwnerID:         o,
					WorkspaceID:     v.WorkspaceID,
					Name:            v.Name,
					SingularName:    v.SingularName,
					PluralName:      v.PluralName,
					Icon:            v.Icon,
					Description:     v.Description,
					Order:           v.Order,
					Color:           v.Color,
					Statuses:        v.Statuses,
					Fields:          v.Fields,
					DefaultForLists: v.DefaultForLists,
					Active:          v.Active,
					Version:         in.Version,
				},
			)
		},
	)
	add(s, "girdra_retire_task_type",
		"Replace the references to a type with another one, then archive the source type.",
		"girdra.write", false, false,
		func(ctx context.Context, in taskTypeRetireMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.ReplaceAndArchiveTaskType(
				ctx,
				o,
				in.ID,
				in.TargetTypeID,
				in.Version,
			)
		})
	add(s, "girdra_replace_base_task_type",
		"Replace the base value task with a configured type and move its references in the space.",
		"girdra.write", false, false,
		func(ctx context.Context, in baseTaskTypeReplaceMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.ReplaceBaseTaskType(
				ctx,
				o,
				in.WorkspaceID,
				in.TargetTypeID,
				in.Version,
			)
		})
	add(s, "girdra_duplicate_task_type", "Duplicate an item type.", "girdra.write", false, false,
		func(ctx context.Context, in duplicateConfigurationMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			v, e := s.productivityConfiguration.GetTaskType(ctx, o, in.ID)
			if e != nil {
				return nil, e
			}

			v.ID = ""
			v.Version = 0

			v.WorkspaceID = in.WorkspaceID
			if in.Name != "" {
				v.Name = in.Name
			}

			return s.productivityConfiguration.CreateTaskType(ctx, v)
		})

	for _, archive := range []bool{true, false} {
		archived := archive

		name, description := "girdra_restore_task_type", "Restore an item type."
		if archived {
			name, description = "girdra_archive_task_type", "Archive an item type."
		}

		add(s, name, description, "girdra.write", false, true, func(ctx context.Context, in versionIn) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.SetTaskTypeArchived(ctx, o, in.ID, in.Version, archived)
		})
	}

	s.productivityItemTemplateTools()
}

func (s *Services) productivityItemTemplateTools() {
	add(s, "girdra_list_item_templates", "List the item templates of a space.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			WorkspaceID string `json:"workspaceId"`
			Archived    *bool  `json:"archived,omitempty"`
		},
		) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.ListItemTemplates(ctx, o, in.WorkspaceID, in.Archived)
		})
	add(s, "girdra_get_item_template", "Read an item template.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.GetItemTemplate(ctx, o, in.ID)
		})
	add(s, "girdra_create_item_template", "Create an item template.", "girdra.write", false, false,
		func(ctx context.Context, in itemTemplateCreateMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.CreateItemTemplate(
				ctx,
				productivity.ItemTemplate{
					OwnerID:       o,
					WorkspaceID:   in.WorkspaceID,
					Name:          in.Name,
					ItemType:      in.ItemType,
					Description:   in.Description,
					Body:          in.Body,
					DefaultStatus: in.DefaultStatus,
					Fields:        in.Fields,
					Relations:     in.Relations,
					Checklists:    in.Checklists,
				},
			)
		})
	add(
		s,
		"girdra_update_item_template",
		"Update an item template with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in itemTemplateUpdateMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			v := in.itemTemplateCreateMCP

			return s.productivityConfiguration.UpdateItemTemplate(
				ctx,
				productivity.ItemTemplate{
					ID:            in.ID,
					OwnerID:       o,
					WorkspaceID:   v.WorkspaceID,
					Name:          v.Name,
					ItemType:      v.ItemType,
					Description:   v.Description,
					Body:          v.Body,
					DefaultStatus: v.DefaultStatus,
					Fields:        v.Fields,
					Relations:     v.Relations,
					Checklists:    v.Checklists,
					Version:       in.Version,
				},
			)
		},
	)
	add(s, "girdra_duplicate_item_template", "Duplicate an item template.", "girdra.write", false, false,
		func(ctx context.Context, in duplicateConfigurationMCP) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			v, e := s.productivityConfiguration.GetItemTemplate(ctx, o, in.ID)
			if e != nil {
				return nil, e
			}

			v.ID = ""
			v.Version = 0

			v.WorkspaceID = in.WorkspaceID
			if in.Name != "" {
				v.Name = in.Name
			}

			return s.productivityConfiguration.CreateItemTemplate(ctx, v)
		})

	for _, archive := range []bool{true, false} {
		archived := archive

		name, description := "girdra_restore_item_template", "Restore an item template."
		if archived {
			name, description = "girdra_archive_item_template", "Archive an item template."
		}

		add(s, name, description, "girdra.write", false, true, func(ctx context.Context, in versionIn) (any, error) {
			o, e := productivityOwner(ctx)
			if e != nil {
				return nil, e
			}

			return s.productivityConfiguration.SetItemTemplateArchived(ctx, o, in.ID, in.Version, archived)
		})
	}
}
