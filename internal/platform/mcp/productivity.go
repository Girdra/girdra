package mcp

import (
	"context"
	"fmt"

	"girdra.dev/girdra/internal/mcpauth"
	"girdra.dev/girdra/internal/productivity"
)

type productivityListIn struct {
	Archived *bool `json:"archived,omitempty"`
}
type savedViewCreateMCP struct {
	Name          string                          `json:"name"                    jsonschema:"Nom de la vue."`
	Domain        string                          `json:"domain"                  jsonschema:"Domaine métier de la vue."`
	Filters       map[string]string               `json:"filters"                 jsonschema:"Filtres de la vue."`
	Sort          string                          `json:"sort"`
	GroupBy       string                          `json:"groupBy"`
	Density       string                          `json:"density"`
	Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
	Location      *productivity.ViewLocation      `json:"location,omitempty"      jsonschema:"Emplacement de la vue : niveau list et identifiant de la liste, ou niveau template sans identifiant pour un modèle de vue."`
	Pinned        bool                            `json:"pinned,omitempty"`
	Protected     bool                            `json:"protected,omitempty"     jsonschema:"Une vue protégée refuse toute modification tant qu'elle n'est pas déprotégée."`
	Default       bool                            `json:"default,omitempty"       jsonschema:"Vue ouverte en premier pour son emplacement ; une seule par emplacement."`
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
	Location      *productivity.ViewLocation      `json:"location,omitempty"      jsonschema:"Emplacement de la vue : niveau list et identifiant de la liste, ou niveau template sans identifiant pour un modèle de vue."`
	Pinned        bool                            `json:"pinned,omitempty"`
	Protected     bool                            `json:"protected,omitempty"     jsonschema:"Une vue protégée refuse toute modification tant qu'elle n'est pas déprotégée."`
	Default       bool                            `json:"default,omitempty"       jsonschema:"Vue ouverte en premier pour son emplacement ; une seule par emplacement."`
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
		return "", fmt.Errorf("sujet OAuth requis")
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
		"Liste les vues enregistrées du propriétaire.",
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
		"Lit une vue enregistrée par son identifiant.",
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
		"Crée une vue enregistrée partagée avec l’interface web.",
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
		"Modifie une vue enregistrée avec version optimiste.",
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
		"Archive une vue enregistrée.",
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
		"Restaure une vue enregistrée.",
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
		"Liste les listes de suivi du propriétaire.",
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
		"Lit une liste de suivi.",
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
		"Crée une liste de suivi avec des identifiants explicites.",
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
		"Modifie une liste de suivi avec version optimiste.",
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
		"Archive une liste de suivi.",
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
		"Restaure une liste de suivi.",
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
	add(s, "girdra_list_productivity_dashboards", "Liste les dashboards de productivité.", "girdra.read", true, false,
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
		"Crée un dashboard configurable lié à des listes.",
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
		"Modifie un dashboard avec contrôle de version.",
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
		"Lit les métriques calculées d’un dashboard.",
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
		"Archive un dashboard avec sa version courante.",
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
	add(s, "girdra_restore_productivity_dashboard", "Restaure un dashboard archivé.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.productivity.ArchiveDashboard(ctx, owner, in.ID, in.Version, true)
		})
}
