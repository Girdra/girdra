package mcp

import (
	"context"
	"fmt"
	"time"

	"girdra.dev/girdra/internal/mcpauth"
	"girdra.dev/girdra/internal/productivity"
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
	Statuses     []productivity.ListStatus   `json:"statuses,omitempty"     jsonschema:"Colonnes de workflow : id (vide pour un nouveau statut), name, color, group active|done|closed."`
	SpaceID      string                      `json:"spaceId,omitempty"      jsonschema:"Espace de la liste ; le premier espace actif (Maison par défaut) si absent."`
	FolderID     string                      `json:"folderId,omitempty"     jsonschema:"Dossier de la liste ; il doit appartenir à l'espace."`
	Order        int                         `json:"order,omitempty"`
	MaxItemDepth int                         `json:"maxItemDepth,omitempty" jsonschema:"Profondeur maximale des items ; 0 applique la limite d'exploitation."`
	ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode,omitempty" jsonschema:"Mode d'ouverture des items: panel, modal ou fullscreen."`

	PullRequestClosingStatusID string `json:"pullRequestClosingStatusId,omitempty" jsonschema:"Statut appliqué aux références Closes TASK-12 fusionnées si aucune règle GitHub Actions n’est configurée pour le dépôt et la liste ; vide conserve le défaut historique."`
	Slug                       string `json:"slug,omitempty"                       jsonschema:"Segment lisible de l'adresse (minuscules, chiffres, tirets), unique à ce niveau ; absent, l'adresse utilise l'identifiant."`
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
	Statuses     []productivity.ListStatus   `json:"statuses,omitempty"     jsonschema:"Colonnes de workflow ; absent pour ne pas les modifier. Renommer un statut (même id) renomme aussi les éléments."`
	ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode,omitempty" jsonschema:"Mode d'ouverture des items: panel, modal ou fullscreen ; absent pour conserver la valeur."`

	PullRequestClosingStatusID *string `json:"pullRequestClosingStatusId,omitempty" jsonschema:"Statut de fallback pour les références Closes TASK-12 fusionnées sans règle GitHub Actions configurée ; chaîne vide restaure le défaut historique."`
	MaxItemDepth               *int    `json:"maxItemDepth,omitempty"               jsonschema:"Profondeur maximale des items ; absent pour conserver la valeur."`
	Slug                       *string `json:"slug,omitempty"                       jsonschema:"Segment lisible de l'adresse ; absent pour conserver la valeur, vide pour revenir à l'identifiant."`
	Version                    uint64  `json:"version"`
}
type spaceMCP struct {
	Name         string                    `json:"name"`
	Description  string                    `json:"description,omitempty"`
	Icon         string                    `json:"icon,omitempty"`
	Color        string                    `json:"color,omitempty"`
	Order        int                       `json:"order,omitempty"`
	ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty" jsonschema:"Mode d'ouverture des items: panel, modal ou fullscreen."`
	Slug         string                    `json:"slug,omitempty"         jsonschema:"Segment lisible de l'adresse (minuscules, chiffres, tirets), unique à ce niveau ; absent, l'adresse utilise l'identifiant."`
}
type spaceUpdateMCP struct {
	ID           string                    `json:"id"`
	Name         string                    `json:"name"`
	Description  string                    `json:"description"`
	Icon         string                    `json:"icon"`
	Color        string                    `json:"color"`
	Order        int                       `json:"order"`
	ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty" jsonschema:"Mode d'ouverture des items: panel, modal ou fullscreen ; absent pour conserver la valeur."`
	Slug         *string                   `json:"slug,omitempty"         jsonschema:"Segment lisible de l'adresse ; absent pour conserver la valeur, vide pour revenir à l'identifiant."`
	Version      uint64                    `json:"version"`
}
type folderMCP struct {
	SpaceID string `json:"spaceId"`
	Name    string `json:"name"`
	Icon    string `json:"icon,omitempty"`
	Color   string `json:"color,omitempty"`
	Order   int    `json:"order,omitempty"`
	Slug    string `json:"slug,omitempty"  jsonschema:"Segment lisible de l'adresse (minuscules, chiffres, tirets), unique à ce niveau ; absent, l'adresse utilise l'identifiant."`
}
type folderUpdateMCP struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Icon    string  `json:"icon"`
	Color   string  `json:"color"`
	Order   int     `json:"order"`
	Slug    *string `json:"slug,omitempty" jsonschema:"Segment lisible de l'adresse ; absent pour conserver la valeur, vide pour revenir à l'identifiant."`
	Version uint64  `json:"version"`
}
type listMoveMCP struct {
	ID       string `json:"id"`
	SpaceID  string `json:"spaceId,omitempty"  jsonschema:"Espace de destination."`
	FolderID string `json:"folderId,omitempty" jsonschema:"Dossier de destination ; absent pour la racine de l'espace."`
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
	Assignees            []string                            `json:"assignees,omitempty"            jsonschema:"Membres du foyer assignés, par identifiant (owner pour le propriétaire) ; absent à la modification pour les conserver, vide pour les retirer."`
	Resource             *productivity.ResourceRef           `json:"sourceRef,omitempty"`
	LegacyResource       *productivity.ResourceRef           `json:"resource,omitempty"`
	Fields               map[string]productivity.CustomValue `json:"fields,omitempty"`
	ShowPullRequestBadge *bool                               `json:"showPullRequestBadge,omitempty" jsonschema:"Affiche les badges de PR liées ; true par défaut à la création."`
	ParentID             string                              `json:"parentId,omitempty"`
	Checklists           []productivity.Checklist            `json:"checklists,omitempty"           jsonschema:"Checklists nommées de l'item, dans l'ordre ; id vide pour une nouvelle checklist ou ligne. En modification, absent conserve les checklists et une liste vide les retire."`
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
	ParentID string `json:"parentId,omitempty" jsonschema:"Parent à attacher ; vide pour remonter à la racine."`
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
		return "", fmt.Errorf("sujet OAuth requis")
	}

	return token.Subject, nil
}

//nolint:gocognit // MCP registration is intentionally kept adjacent to its tool contracts.
func (s *Services) organizationTools() {
	if s.organization == nil {
		return
	}

	add(s, "girdra_list_lists", "Liste les listes d’organisation accessibles.", "girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListLists(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_list", "Crée une liste d’organisation.", "girdra.write", false, false,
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
		"Modifie une liste d’organisation avec version optimiste.",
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
	add(s, "girdra_archive_list", "Archive une liste d’organisation.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveList(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_list", "Restaure une liste d’organisation.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveList(ctx, owner, in.ID, in.Version, true)
		})
	s.hierarchyTools()
	add(s, "girdra_create_item", "Crée un item typé dans une liste.", "girdra.write", false, false,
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
	add(s, "girdra_update_item", "Modifie un item avec version optimiste.", "girdra.write", false, false,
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
		"Attache un item à un parent ou le détache vers la racine.",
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
	add(s, "girdra_list_items", "Liste les items d’une liste.", "girdra.read", true, false,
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
	add(s, "girdra_get_item", "Lit un item.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.GetItem(ctx, owner, in.ID)
		})
	add(s, "girdra_archive_item", "Archive un item.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItem(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_item", "Restaure un item.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveItem(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_create_item_comment", "Ajoute un commentaire Markdown à un item.", "girdra.write", false, false,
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
	add(s, "girdra_list_item_comments", "Recherche les commentaires d’un item.", "girdra.read", true, false,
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
	add(s, "girdra_update_item_comment", "Modifie un commentaire avec version optimiste.", "girdra.write", false, false,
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
		"Archive un commentaire sans effacer son historique.",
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
	add(s, "girdra_list_item_links", "Liste les relations et liens externes d’un item.", "girdra.read", true, false,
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
		"Compte, pour des items d’une liste, les relations actives : related (liés), "+
			"blockedBy (bloqueurs encore ouverts) et blocking (items ouverts qu’il bloque).",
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
		"Ajoute une relation ou un lien web à un item. kind : related (Lié à), duplicate, "+
			"blocks (Bloque ; inverse=true pour Bloqué par, cycle refusé) ou web (url).",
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
	add(s, "girdra_update_item_link", "Modifie un lien avec version optimiste.", "girdra.write", false, false,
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
		"Retire un lien des deux côtés avec version optimiste.",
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
	add(s, "girdra_list_fields", "Liste les définitions de champs d’une liste.", "girdra.read", true, false,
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
	add(s, "girdra_get_field", "Lit une définition de champ.", "girdra.read", true, false,
		func(ctx context.Context, in idIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.GetField(ctx, owner, in.ID)
		})
	add(s, "girdra_create_field", "Crée une définition de champ.", "girdra.write", false, false,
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
	add(s, "girdra_update_field", "Modifie une définition de champ.", "girdra.write", false, false,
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
	add(s, "girdra_archive_field", "Archive une définition de champ.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveField(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_field", "Restaure une définition de champ.", "girdra.write", false, false,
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
	add(s, "girdra_list_spaces", "Liste les espaces (Maison, projets…) qui regroupent les dossiers et les listes.",
		"girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListSpaces(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_space", "Crée un espace.", "girdra.write", false, false,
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
	add(s, "girdra_update_space", "Modifie un espace avec version optimiste.", "girdra.write", false, false,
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
	add(s, "girdra_archive_space", "Archive un espace vide.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveSpace(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_space", "Restaure un espace archivé.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveSpace(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_list_folders", "Liste les dossiers qui regroupent les listes d'un espace par catégorie.",
		"girdra.read", true, false,
		func(ctx context.Context, in productivityListIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ListFolders(ctx, owner, productivity.OrganizationFilter{Archived: in.Archived})
		})
	add(s, "girdra_create_folder", "Crée un dossier dans un espace.", "girdra.write", false, false,
		func(ctx context.Context, in folderMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.CreateFolder(ctx, owner, productivity.Folder{
				SpaceID: in.SpaceID, Name: in.Name, Icon: in.Icon, Color: in.Color, Order: in.Order, Slug: in.Slug,
			})
		})
	add(s, "girdra_update_folder", "Modifie un dossier avec version optimiste ; son espace ne change pas.",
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
	add(s, "girdra_archive_folder", "Archive un dossier vide.", "girdra.write", false, true,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveFolder(ctx, owner, in.ID, in.Version, false)
		})
	add(s, "girdra_restore_folder", "Restaure un dossier archivé.", "girdra.write", false, false,
		func(ctx context.Context, in versionIn) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.ArchiveFolder(ctx, owner, in.ID, in.Version, true)
		})
	add(s, "girdra_move_list", "Déplace une liste vers un espace ou un dossier et fixe son rang.",
		"girdra.write", false, false,
		func(ctx context.Context, in listMoveMCP) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			return s.organization.MoveList(ctx, owner, in.ID, in.Version, in.SpaceID, in.FolderID, in.Order)
		})
}
