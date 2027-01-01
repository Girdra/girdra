package mcp

import (
	"context"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
)

type organizationListMCP struct {
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	Domain       string                      `json:"domain"`
	Icon         string                      `json:"icon"`
	Color        string                      `json:"color"`
	Visibility   productivity.ListVisibility `json:"visibility"`
	SharedWith   []string                    `json:"sharedWith,omitempty"`
	Commands     []productivity.ListCommand  `json:"commands,omitempty"`
	Statuses     []productivity.ListStatus   `json:"statuses,omitempty"     jsonschema:"Statuses of the list: id (empty for a new status), name, color, group active|done|closed."`
	SpaceID      string                      `json:"spaceId,omitempty"      jsonschema:"Space of the list; the first active space when absent."`
	FolderID     string                      `json:"folderId,omitempty"     jsonschema:"Folder of the list; it must belong to the space."`
	Order        int                         `json:"order,omitempty"`
	MaxItemDepth int                         `json:"maxItemDepth,omitempty" jsonschema:"Maximum depth of the items; 0 applies the limit of the instance."`
	ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode,omitempty" jsonschema:"How items open: panel, modal or fullscreen."`

	PullRequestClosingStatusID string `json:"pullRequestClosingStatusId,omitempty" jsonschema:"Status applied when a merged pull request says Closes TASK-12 and no GitHub Actions rule exists for the repository and the list; empty uses the default status."`
	Slug                       string `json:"slug,omitempty"                       jsonschema:"Readable part of the address (lowercase letters, digits, hyphens), unique at this level; when absent, the address uses the ID."`
}
type organizationListUpdateMCP struct {
	ID           string                      `json:"id"`
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	Domain       string                      `json:"domain"`
	Icon         string                      `json:"icon"`
	Color        string                      `json:"color"`
	Visibility   productivity.ListVisibility `json:"visibility"`
	SharedWith   []string                    `json:"sharedWith,omitempty"`
	Commands     []productivity.ListCommand  `json:"commands,omitempty"`
	Statuses     []productivity.ListStatus   `json:"statuses,omitempty"     jsonschema:"Statuses of the list; absent keeps them. Renaming a status (same id) also updates its items."`
	ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode,omitempty" jsonschema:"How items open: panel, modal or fullscreen; absent keeps the value."`

	PullRequestClosingStatusID *string `json:"pullRequestClosingStatusId,omitempty" jsonschema:"Status applied when a merged pull request says Closes TASK-12 and no GitHub Actions rule exists; an empty string restores the default status."`
	MaxItemDepth               *int    `json:"maxItemDepth,omitempty"               jsonschema:"Maximum depth of the items; absent keeps the value."`
	Slug                       *string `json:"slug,omitempty"                       jsonschema:"Readable part of the address; absent keeps the value, empty goes back to the ID."`
	Version                    uint64  `json:"version"`
}
type spaceMCP struct {
	Name         string                    `json:"name"`
	Description  string                    `json:"description,omitempty"`
	Icon         string                    `json:"icon,omitempty"`
	Color        string                    `json:"color,omitempty"`
	Order        int                       `json:"order,omitempty"`
	ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty" jsonschema:"How items open: panel, modal or fullscreen."`
	Slug         string                    `json:"slug,omitempty"         jsonschema:"Readable part of the address (lowercase letters, digits, hyphens), unique at this level; when absent, the address uses the ID."`
}
type spaceUpdateMCP struct {
	ID           string                    `json:"id"`
	Name         string                    `json:"name"`
	Description  string                    `json:"description"`
	Icon         string                    `json:"icon"`
	Color        string                    `json:"color"`
	Order        int                       `json:"order"`
	ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty" jsonschema:"How items open: panel, modal or fullscreen; absent keeps the value."`
	Slug         *string                   `json:"slug,omitempty"         jsonschema:"Readable part of the address; absent keeps the value, empty goes back to the ID."`
	Version      uint64                    `json:"version"`
}
type folderMCP struct {
	SpaceID string `json:"spaceId"`
	Name    string `json:"name"`
	Icon    string `json:"icon,omitempty"`
	Color   string `json:"color,omitempty"`
	Order   int    `json:"order,omitempty"`
	Slug    string `json:"slug,omitempty"  jsonschema:"Readable part of the address (lowercase letters, digits, hyphens), unique at this level; when absent, the address uses the ID."`
}
type folderUpdateMCP struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Icon    string  `json:"icon"`
	Color   string  `json:"color"`
	Order   int     `json:"order"`
	Slug    *string `json:"slug,omitempty" jsonschema:"Readable part of the address; absent keeps the value, empty goes back to the ID."`
	Version uint64  `json:"version"`
}
type listMoveMCP struct {
	ID       string `json:"id"`
	SpaceID  string `json:"spaceId,omitempty"  jsonschema:"Target space."`
	FolderID string `json:"folderId,omitempty" jsonschema:"Target folder; absent for the root of the space."`
	Order    int    `json:"order"`
	Version  uint64 `json:"version"`
}
type organizationItemMCP struct {
	ListID               string                              `json:"listId"`
	Type                 string                              `json:"type"`
	Title                string                              `json:"title"`
	Description          string                              `json:"description"`
	Status               string                              `json:"status"`
	Order                int                                 `json:"order"`
	DueAt                *time.Time                          `json:"dueAt,omitempty"`
	CompletedAt          *time.Time                          `json:"completedAt,omitempty"`
	Owner                string                              `json:"owner"`
	Assignees            []string                            `json:"assignees,omitempty"            jsonschema:"Assigned members, by ID (owner for the owner); in an update, absent keeps them and empty removes them."`
	Resource             *productivity.ResourceRef           `json:"sourceRef,omitempty"`
	LegacyResource       *productivity.ResourceRef           `json:"resource,omitempty"`
	Fields               map[string]productivity.CustomValue `json:"fields,omitempty"`
	ShowPullRequestBadge *bool                               `json:"showPullRequestBadge,omitempty" jsonschema:"Show the badges of linked pull requests; true by default for a new item."`
	ParentID             string                              `json:"parentId,omitempty"`
	Checklists           []productivity.Checklist            `json:"checklists,omitempty"           jsonschema:"Named checklists of the item, in order; empty id for a new checklist or line. In an update, absent keeps the checklists and an empty list removes them."`
}
type organizationItemUpdateMCP struct {
	ID string
	organizationItemMCP
	Version uint64
}

func boolOrDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}

	return *value
}

type organizationItemParentMCP struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty" jsonschema:"New parent; empty moves the item to the root."`
	Version  uint64 `json:"version"`
}

func itemSourceRef(sourceRef, legacy *productivity.ResourceRef) *productivity.ResourceRef {
	if sourceRef != nil {
		return sourceRef
	}

	return legacy
}

type organizationFieldMCP struct {
	ListID     string                    `json:"listId"`
	Name       string                    `json:"name"`
	Type       productivity.FieldType    `json:"type"`
	Order      int                       `json:"order"`
	Default    *productivity.CustomValue `json:"default,omitempty"`
	Validation map[string]string         `json:"validation,omitempty"`
	Options    []string                  `json:"options,omitempty"`
}
type organizationFieldUpdateMCP struct {
	ID string
	organizationFieldMCP
	Version uint64
}

func organizationOwner(ctx context.Context) (string, error) {
	token, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || token.Subject == "" {
		return "", fmt.Errorf("OAuth subject required")
	}

	return token.Subject, nil
}

//nolint:gocognit // MCP registration is intentionally kept adjacent to its tool contracts.
func (s *Services) organizationTools() {
	if s.organization == nil {
		return
	}

	add(s, "girdra_list_lists", "List the accessible lists.", "girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListLists(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_list", "Create a list.", "girdra.write", false, false,
		func(ctx context.Context, in organizationListMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateList(ctx, owner, productivity.OrganizationList{
				Name: in.Name, Description: in.Description, Domain: in.Domain, Icon: in.Icon,
				Color: in.Color, Visibility: in.Visibility, SharedWith: in.SharedWith, Commands: in.Commands,
				Statuses: in.Statuses, SpaceID: in.SpaceID, FolderID: in.FolderID, Order: in.Order,
				ItemOpenMode: in.ItemOpenMode, MaxItemDepth: in.MaxItemDepth, Slug: in.Slug,
				PullRequestClosingStatusID: in.PullRequestClosingStatusID,
			})
		})
	add(
		s,
		"girdra_update_list",
		"Update a list with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in organizationListUpdateMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			list := productivity.OrganizationList{
				ID:           in.ID,
				OwnerID:      owner,
				Name:         in.Name,
				Description:  in.Description,
				Domain:       in.Domain,
				Icon:         in.Icon,
				Color:        in.Color,
				Visibility:   in.Visibility,
				SharedWith:   in.SharedWith,
				Commands:     in.Commands,
				Statuses:     in.Statuses,
				ItemOpenMode: in.ItemOpenMode,
				Version:      in.Version,
			}
			if in.PullRequestClosingStatusID != nil {
				list.PullRequestClosingStatusID = *in.PullRequestClosingStatusID
				list.PullRequestClosingStatusSet = true
			}

			if in.Slug != nil {
				list.Slug, list.SlugSet = *in.Slug, true
			}

			if in.MaxItemDepth != nil {
				list.MaxItemDepth = *in.MaxItemDepth
				list.MaxItemDepthSet = true
			}

			return s.organization.UpdateList(ctx, list)
		},
	)
	add(s, "girdra_archive_list", "Archive a list.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveList(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_list", "Restore a list.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveList(ctx, owner, in.ID, in.Version, true)
		})
	s.hierarchyTools()
	add(s, "girdra_create_item", "Create an item with a type in a list.", "girdra.write", false, false,
		func(ctx context.Context, in organizationItemMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateItem(
				ctx,
				owner,
				in.ListID,
				productivity.Item{
					Type:                 in.Type,
					Title:                in.Title,
					Description:          in.Description,
					Status:               in.Status,
					Order:                in.Order,
					DueAt:                in.DueAt,
					CompletedAt:          in.CompletedAt,
					Owner:                in.Owner,
					Assignees:            in.Assignees,
					Resource:             itemSourceRef(in.Resource, in.LegacyResource),
					Fields:               in.Fields,
					ShowPullRequestBadge: boolOrDefault(in.ShowPullRequestBadge, true),
					ParentID:             in.ParentID,
					Checklists:           in.Checklists,
				},
			)
		})
	add(s, "girdra_update_item", "Update an item with a version check.", "girdra.write", false, false,
		func(ctx context.Context, in organizationItemUpdateMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			showBadge := false

			if in.ShowPullRequestBadge == nil {
				current, getErr := s.organization.GetItem(ctx, owner, in.ID)
				if getErr != nil {
					return nil, getErr
				}

				showBadge = current.ShowPullRequestBadge
			} else {
				showBadge = *in.ShowPullRequestBadge
			}

			return s.organization.UpdateItem(
				ctx,
				productivity.Item{
					ID:                   in.ID,
					ListID:               in.ListID,
					OwnerID:              owner,
					Type:                 in.Type,
					Title:                in.Title,
					Description:          in.Description,
					Status:               in.Status,
					Order:                in.Order,
					DueAt:                in.DueAt,
					CompletedAt:          in.CompletedAt,
					Owner:                in.Owner,
					Assignees:            in.Assignees,
					Resource:             itemSourceRef(in.Resource, in.LegacyResource),
					Fields:               in.Fields,
					ShowPullRequestBadge: showBadge,
					Checklists:           in.Checklists,
					Version:              in.Version,
				},
			)
		})
	add(
		s,
		"girdra_set_item_parent",
		"Attach an item to a parent, or move it to the root.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in organizationItemParentMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.SetItemParent(ctx, owner, in.ID, in.ParentID, in.Version)
		},
	)
	add(s, "girdra_list_items", "List the items of a list.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			ListID        string `json:"listId"`
			Archived      *bool  `json:"archived,omitempty"`
			HasParent     *bool  `json:"hasParent,omitempty"`
			IsParent      *bool  `json:"isParent,omitempty"`
			ParentID      string `json:"parentId,omitempty"`
			ParentType    string `json:"parentType,omitempty"`
			Depth         *int   `json:"depth,omitempty"`
			DescendantsOf string `json:"descendantsOf,omitempty"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListItems(
				ctx,
				owner,
				in.ListID,
				productivity.OrganizationFilter{
					Archived: in.Archived, HasParent: in.HasParent, IsParent: in.IsParent,
					ParentID: in.ParentID, ParentType: in.ParentType, Depth: in.Depth,
					DescendantsOf: in.DescendantsOf,
				},
			)
		})
	add(s, "girdra_get_item", "Read an item.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.GetItem(ctx, owner, in.ID)
		})
	add(s, "girdra_archive_item", "Archive an item.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItem(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_item", "Restore an item.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItem(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_create_item_comment", "Add a Markdown comment to an item.", "girdra.write", false, false,
		func(ctx context.Context, in struct {
			ItemID string `json:"itemId"`
			Body   string `json:"body"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateItemComment(ctx, owner, in.ItemID, in.Body)
		})
	add(s, "girdra_list_item_comments", "Search the comments of an item.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			ItemID   string `json:"itemId"`
			Query    string `json:"query,omitempty"`
			Archived bool   `json:"archived,omitempty"`
			Cursor   string `json:"cursor,omitempty"`
			Limit    int    `json:"limit,omitempty"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.SearchItemComments(
				ctx, owner, in.ItemID, in.Query, in.Archived, in.Cursor, in.Limit,
			)
		})
	add(s, "girdra_update_item_comment", "Update a comment with a version check.", "girdra.write", false, false,
		func(ctx context.Context, in struct {
			ItemID    string `json:"itemId"`
			CommentID string `json:"commentId"`
			Body      string `json:"body"`
			Version   uint64 `json:"version"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.UpdateItemComment(ctx, owner, in.ItemID, in.CommentID, in.Body, in.Version)
		})
	add(
		s,
		"girdra_archive_item_comment",
		"Archive a comment. Its history is kept.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in struct {
			ItemID    string `json:"itemId"`
			CommentID string `json:"commentId"`
			Version   uint64 `json:"version"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItemComment(ctx, owner, in.ItemID, in.CommentID, in.Version, false)
		},
	)
	add(s, "girdra_list_item_links", "List the relations and external links of an item.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			ItemID string `json:"itemId"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListItemLinks(ctx, owner, in.ItemID)
		})
	add(s, "girdra_list_item_link_badges",
		"Count the active relations of items of a list: related, "+
			"blockedBy (blockers still open) and blocking (open items that it blocks).",
		"girdra.read", true, false,
		func(ctx context.Context, in struct {
			ListID  string   `json:"listId"`
			ItemIDs []string `json:"itemIds"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListItemLinkBadges(ctx, owner, in.ListID, in.ItemIDs)
		})
	add(s, "girdra_create_item_link",
		"Add a relation or a web link to an item. kind: related, duplicate, "+
			"blocks (inverse=true for blocked by; cycles are refused) or web (url).",
		"girdra.write", false, false,
		func(ctx context.Context, in struct {
			ItemID       string                    `json:"itemId"`
			TargetItemID string                    `json:"targetItemId,omitempty"`
			Kind         productivity.ItemLinkKind `json:"kind"`
			URL          string                    `json:"url,omitempty"`
			Title        string                    `json:"title,omitempty"`
			Inverse      bool                      `json:"inverse,omitempty"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateItemLink(ctx, owner, in.ItemID, productivity.ItemLink{
				TargetItemID: in.TargetItemID, Kind: in.Kind, URL: in.URL, Title: in.Title,
				Inverse: in.Inverse,
			})
		})
	add(s, "girdra_update_item_link", "Update a link with a version check.", "girdra.write", false, false,
		func(ctx context.Context, in struct {
			ItemID       string                    `json:"itemId"`
			LinkID       string                    `json:"linkId"`
			TargetItemID string                    `json:"targetItemId,omitempty"`
			Kind         productivity.ItemLinkKind `json:"kind"`
			URL          string                    `json:"url,omitempty"`
			Title        string                    `json:"title,omitempty"`
			Inverse      bool                      `json:"inverse,omitempty"`
			Version      uint64                    `json:"version"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.UpdateItemLink(ctx, owner, in.ItemID, in.LinkID, productivity.ItemLink{
				TargetItemID: in.TargetItemID, Kind: in.Kind, URL: in.URL, Title: in.Title,
				Inverse: in.Inverse,
			}, in.Version)
		})
	add(
		s,
		"girdra_archive_item_link",
		"Remove a link from both sides with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in struct {
			ItemID  string `json:"itemId"`
			LinkID  string `json:"linkId"`
			Version uint64 `json:"version"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItemLink(ctx, owner, in.ItemID, in.LinkID, in.Version)
		},
	)
	add(s, "girdra_list_fields", "List the field definitions of a list.", "girdra.read", true, false,
		func(ctx context.Context, in struct {
			ListID   string `json:"listId"`
			Archived *bool  `json:"archived,omitempty"`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListFields(
				ctx,
				owner,
				in.ListID,
				productivity.OrganizationFilter{Archived: in.Archived},
			)
		})
	add(s, "girdra_get_field", "Read a field definition.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.GetField(ctx, owner, in.ID)
		})
	add(s, "girdra_create_field", "Create a field definition.", "girdra.write", false, false,
		func(ctx context.Context, in organizationFieldMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateField(
				ctx,
				owner,
				in.ListID,
				productivity.FieldDefinition{
					Name:       in.Name,
					Type:       in.Type,
					Order:      in.Order,
					Default:    in.Default,
					Validation: in.Validation,
					Options:    in.Options,
				},
			)
		})
	add(s, "girdra_update_field", "Update a field definition.", "girdra.write", false, false,
		func(ctx context.Context, in organizationFieldUpdateMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.UpdateField(
				ctx,
				productivity.FieldDefinition{
					ID:         in.ID,
					ListID:     in.ListID,
					OwnerID:    owner,
					Name:       in.Name,
					Type:       in.Type,
					Order:      in.Order,
					Default:    in.Default,
					Validation: in.Validation,
					Options:    in.Options,
					Version:    in.Version,
				},
			)
		})
	add(s, "girdra_archive_field", "Archive a field definition.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveField(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_field", "Restore a field definition.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveField(ctx, owner, in.ID, in.Version, true)
		})
}

//nolint:gocognit // Space, folder and move tools share one registration block, like the list tools.
func (s *Services) hierarchyTools() {
	add(s, "girdra_list_spaces", "List the spaces, which group folders and lists.",
		"girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListSpaces(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_space", "Create a space.", "girdra.write", false, false,
		func(ctx context.Context, in spaceMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateSpace(ctx, owner, productivity.Space{
				Name: in.Name, Description: in.Description, Icon: in.Icon, Color: in.Color, Order: in.Order,
				ItemOpenMode: in.ItemOpenMode, Slug: in.Slug,
			})
		})
	add(s, "girdra_update_space", "Update a space with a version check.", "girdra.write", false, false,
		func(ctx context.Context, in spaceUpdateMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			space := productivity.Space{
				ID: in.ID, OwnerID: owner, Name: in.Name, Description: in.Description, Icon: in.Icon,
				Color: in.Color, Order: in.Order, ItemOpenMode: in.ItemOpenMode, Version: in.Version,
			}
			if in.Slug != nil {
				space.Slug, space.SlugSet = *in.Slug, true
			}

			return s.organization.UpdateSpace(ctx, space)
		})
	add(s, "girdra_archive_space", "Archive an empty space.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveSpace(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_space", "Restore an archived space.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveSpace(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_list_folders", "List the folders, which group the lists of a space.",
		"girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListFolders(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_folder", "Create a folder in a space.", "girdra.write", false, false,
		func(ctx context.Context, in folderMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateFolder(ctx, owner, productivity.Folder{
				SpaceID: in.SpaceID, Name: in.Name, Icon: in.Icon, Color: in.Color, Order: in.Order, Slug: in.Slug,
			})
		})
	add(s, "girdra_update_folder", "Update a folder with a version check; its space does not change.",
		"girdra.write", false, false,
		func(ctx context.Context, in folderUpdateMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			folder := productivity.Folder{
				ID: in.ID, OwnerID: owner, Name: in.Name, Icon: in.Icon, Color: in.Color,
				Order: in.Order, Version: in.Version,
			}
			if in.Slug != nil {
				folder.Slug, folder.SlugSet = *in.Slug, true
			}

			return s.organization.UpdateFolder(ctx, folder)
		})
	add(s, "girdra_archive_folder", "Archive an empty folder.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveFolder(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_folder", "Restore an archived folder.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveFolder(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_move_list", "Move a list to a space or a folder and set its position.",
		"girdra.write", false, false,
		func(ctx context.Context, in listMoveMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.MoveList(ctx, owner, in.ID, in.Version, in.SpaceID, in.FolderID, in.Order)
		})
}
