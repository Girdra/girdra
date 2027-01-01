package mcp

import (
	"context"
	"fmt"

	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
)

type productivityListIn struct {
	Archived *bool `json:"archived,omitempty"`
}
type savedViewCreateMCP struct {
	Name          string                          `json:"name"                    jsonschema:"Name of the view."`
	Domain        string                          `json:"domain"                  jsonschema:"Domain of the view."`
	Filters       map[string]string               `json:"filters"                 jsonschema:"Filters of the view."`
	Sort          string                          `json:"sort"`
	GroupBy       string                          `json:"groupBy"`
	Density       string                          `json:"density"`
	Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
	Location      *productivity.ViewLocation      `json:"location,omitempty"      jsonschema:"Location of the view: level list with the ID of the list, or level template without an ID for a view template."`
	Pinned        bool                            `json:"pinned,omitempty"`
	Protected     bool                            `json:"protected,omitempty"     jsonschema:"A protected view refuses every change until it is unprotected."`
	Default       bool                            `json:"default,omitempty"       jsonschema:"View opened first at its location; one per location."`
	Icon          string                          `json:"icon,omitempty"`
	Order         int                             `json:"order,omitempty"`
}
type savedViewUpdateMCP struct {
	ID            string                          `json:"id"`
	Name          string                          `json:"name"`
	Domain        string                          `json:"domain"`
	Filters       map[string]string               `json:"filters"`
	Sort          string                          `json:"sort"`
	GroupBy       string                          `json:"groupBy"`
	Density       string                          `json:"density"`
	Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
	Location      *productivity.ViewLocation      `json:"location,omitempty"      jsonschema:"Location of the view: level list with the ID of the list, or level template without an ID for a view template."`
	Pinned        bool                            `json:"pinned,omitempty"`
	Protected     bool                            `json:"protected,omitempty"     jsonschema:"A protected view refuses every change until it is unprotected."`
	Default       bool                            `json:"default,omitempty"       jsonschema:"View opened first at its location; one per location."`
	Icon          string                          `json:"icon,omitempty"`
	Order         int                             `json:"order,omitempty"`
	Version       uint64                          `json:"version"`
}
type followUpCreateMCP struct {
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Domain      string                     `json:"domain"`
	Order       int                        `json:"order"`
	Resources   []productivity.ResourceRef `json:"resources"`
}
type followUpUpdateMCP struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Domain      string                     `json:"domain"`
	Order       int                        `json:"order"`
	Resources   []productivity.ResourceRef `json:"resources"`
	Version     uint64                     `json:"version"`
}
type dashboardCreateMCP struct {
	Name    string                         `json:"name"`
	ListIDs []string                       `json:"listIds"`
	Widgets []productivity.DashboardWidget `json:"widgets"`
}
type dashboardUpdateMCP struct {
	ID      string                         `json:"id"`
	Name    string                         `json:"name"`
	ListIDs []string                       `json:"listIds"`
	Widgets []productivity.DashboardWidget `json:"widgets"`
	Version uint64                         `json:"version"`
}

func productivityOwner(ctx context.Context) (string, error) {
	t, ok := ctx.Value(tokenKey{}).(mcpauth.Token)
	if !ok || t.Subject == "" {
		return "", fmt.Errorf("OAuth subject required")
	}

	return t.Subject, nil
}

func (s *Services) productivityTools() {
	if s.productivity == nil {
		return
	}

	add(
		s,
		"girdra_list_saved_views",
		"List the saved views of the owner.",
		"girdra.read",
		true,
		false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ListViews(ctx, owner, productivity.Filter{Archived: in.Archived})
		},
	)
	add(
		s,
		"girdra_get_saved_view",
		"Read a saved view by ID.",
		"girdra.read",
		true,
		false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.GetView(ctx, owner, in.ID)
		},
	)
	add(
		s,
		"girdra_create_saved_view",
		"Create a saved view, also visible in the web interface.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in savedViewCreateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.CreateSavedView(ctx, productivity.SavedView{
				OwnerID:       owner,
				Name:          in.Name,
				Domain:        in.Domain,
				Filters:       in.Filters,
				Sort:          in.Sort,
				GroupBy:       in.GroupBy,
				Density:       in.Density,
				Configuration: in.Configuration,
				Location:      in.Location,
				Pinned:        in.Pinned,
				Protected:     in.Protected,
				Default:       in.Default,
				Icon:          in.Icon,
				Order:         in.Order,
			})
		},
	)
	add(
		s,
		"girdra_update_saved_view",
		"Update a saved view with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in savedViewUpdateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.UpdateView(
				ctx,
				productivity.SavedView{
					ID:            in.ID,
					OwnerID:       owner,
					Name:          in.Name,
					Domain:        in.Domain,
					Filters:       in.Filters,
					Sort:          in.Sort,
					GroupBy:       in.GroupBy,
					Density:       in.Density,
					Configuration: in.Configuration,
					Location:      in.Location,
					Pinned:        in.Pinned,
					Protected:     in.Protected,
					Default:       in.Default,
					Icon:          in.Icon,
					Order:         in.Order,
					Version:       in.Version,
				},
			)
		},
	)
	add(
		s,
		"girdra_archive_saved_view",
		"Archive a saved view.",
		"girdra.write",
		false,
		true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveView(ctx, owner, in.ID, in.Version, false)
		},
	)
	add(
		s,
		"girdra_restore_saved_view",
		"Restore a saved view.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveView(ctx, owner, in.ID, in.Version, true)
		},
	)
	add(
		s,
		"girdra_list_follow_up_lists",
		"List the follow-up lists of the owner.",
		"girdra.read",
		true,
		false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ListLists(ctx, owner, productivity.Filter{Archived: in.Archived})
		},
	)
	add(
		s,
		"girdra_get_follow_up_list",
		"Read a follow-up list.",
		"girdra.read",
		true,
		false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.GetList(ctx, owner, in.ID)
		},
	)
	add(
		s,
		"girdra_create_follow_up_list",
		"Create a follow-up list from explicit IDs.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in followUpCreateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.CreateList(ctx, owner, in.Name, in.Description, in.Domain, in.Order, in.Resources)
		},
	)
	add(
		s,
		"girdra_update_follow_up_list",
		"Update a follow-up list with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in followUpUpdateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.UpdateList(
				ctx,
				productivity.FollowUpList{
					ID:          in.ID,
					OwnerID:     owner,
					Name:        in.Name,
					Description: in.Description,
					Domain:      in.Domain,
					Order:       in.Order,
					Resources:   in.Resources,
					Version:     in.Version,
				},
			)
		},
	)
	add(
		s,
		"girdra_archive_follow_up_list",
		"Archive a follow-up list.",
		"girdra.write",
		false,
		true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveList(ctx, owner, in.ID, in.Version, false)
		},
	)
	add(
		s,
		"girdra_restore_follow_up_list",
		"Restore a follow-up list.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveList(ctx, owner, in.ID, in.Version, true)
		},
	)
	s.productivityDashboardTools()
}

func (s *Services) productivityDashboardTools() {
	add(s, "girdra_list_productivity_dashboards", "List the dashboards.", "girdra.read", true, false,
		func(ctx context.Context, _ struct{}) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ListDashboards(ctx, owner)
		})
	add(
		s,
		"girdra_create_productivity_dashboard",
		"Create a configurable dashboard linked to lists.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in dashboardCreateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.CreateDashboard(ctx, owner, in.Name, in.ListIDs, in.Widgets)
		},
	)
	add(
		s,
		"girdra_update_productivity_dashboard",
		"Update a dashboard with a version check.",
		"girdra.write",
		false,
		false,
		func(ctx context.Context, in dashboardUpdateMCP) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.UpdateDashboard(ctx, productivity.Dashboard{
				ID: in.ID, OwnerID: owner, Name: in.Name, ListIDs: in.ListIDs, Widgets: in.Widgets, Version: in.Version,
			})
		},
	)
	add(
		s,
		"girdra_get_productivity_dashboard",
		"Read the computed metrics of a dashboard.",
		"girdra.read",
		true,
		false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.BuildDashboardReadModel(ctx, owner, in.ID)
		},
	)
	add(
		s,
		"girdra_archive_productivity_dashboard",
		"Archive a dashboard with its current version.",
		"girdra.write",
		false,
		true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveDashboard(ctx, owner, in.ID, in.Version, false)
		},
	)
	add(s, "girdra_restore_productivity_dashboard", "Restore an archived dashboard.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveDashboard(ctx, owner, in.ID, in.Version, true)
		})
}
