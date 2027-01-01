package mongo

import (
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

type savedViewDTO struct {
	ID            string                `bson:"id"`
	OwnerID       string                `bson:"owner_id"`
	Name          string                `bson:"name"`
	Domain        string                `bson:"domain"`
	Sort          string                `bson:"sort"`
	GroupBy       string                `bson:"group_by"`
	Density       string                `bson:"density"`
	Filters       map[string]string     `bson:"filters"`
	Configuration *viewConfigurationDTO `bson:"configuration,omitempty"`
	Location      *viewLocationDTO      `bson:"location,omitempty"`
	Pinned        bool                  `bson:"pinned,omitempty"`
	Protected     bool                  `bson:"protected,omitempty"`
	Default       bool                  `bson:"is_default,omitempty"`
	Icon          string                `bson:"icon,omitempty"`
	Order         int                   `bson:"order,omitempty"`
	Version       uint64                `bson:"version"`
	ArchivedAt    *time.Time            `bson:"archived_at,omitempty"`
	CreatedAt     *time.Time            `bson:"created_at"`
	UpdatedAt     *time.Time            `bson:"updated_at"`
}
type dashboardDTO struct {
	ID         string               `bson:"id"`
	OwnerID    string               `bson:"owner_id"`
	Name       string               `bson:"name"`
	ListIDs    []string             `bson:"list_ids"`
	Widgets    []dashboardWidgetDTO `bson:"widgets"`
	Version    uint64               `bson:"version"`
	ArchivedAt *time.Time           `bson:"archived_at,omitempty"`
	CreatedAt  *time.Time           `bson:"created_at"`
	UpdatedAt  *time.Time           `bson:"updated_at"`
}
type followUpListDTO struct {
	ID          string           `bson:"id"`
	OwnerID     string           `bson:"owner_id"`
	Name        string           `bson:"name"`
	Description string           `bson:"description"`
	Domain      string           `bson:"domain"`
	Order       int              `bson:"order"`
	Resources   []resourceRefDTO `bson:"resources"`
	Version     uint64           `bson:"version"`
	ArchivedAt  *time.Time       `bson:"archived_at"`
	CreatedAt   *time.Time       `bson:"created_at"`
	UpdatedAt   *time.Time       `bson:"updated_at"`
}
type organizationListDTO struct {
	ID                      string                      `bson:"id"`
	OwnerID                 string                      `bson:"owner_id"`
	ItemPrefix              string                      `bson:"item_prefix,omitempty"`
	Name                    string                      `bson:"name"`
	Description             string                      `bson:"description"`
	Domain                  string                      `bson:"domain"`
	Icon                    string                      `bson:"icon"`
	Color                   string                      `bson:"color"`
	Visibility              productivity.ListVisibility `bson:"visibility"`
	SharedWith              []string                    `bson:"shared_with"`
	TagOptions              []string                    `bson:"tag_options,omitempty"`
	StandardPriorityDefault string                      `bson:"standard_priority_default,omitempty"`
	PriorityName            string                      `bson:"priority_name,omitempty"`
	PriorityOptions         []string                    `bson:"priority_options,omitempty"`
	StandardTagsDefault     []string                    `bson:"standard_tags_default,omitempty"`
	Commands                []listCommandDTO            `bson:"commands"`
	Statuses                []listStatusDTO             `bson:"statuses,omitempty"`
	StatusSets              []statusSetDTO              `bson:"status_sets,omitempty"`
	SpaceID                 string                      `bson:"space_id,omitempty"`
	FolderID                string                      `bson:"folder_id,omitempty"`
	Order                   int                         `bson:"order,omitempty"`
	MaxItemDepth            int                         `bson:"max_item_depth,omitempty"`
	ItemOpenMode            productivity.ItemOpenMode   `bson:"item_open_mode,omitempty"`
	Slug                    string                      `bson:"slug,omitempty"`

	PullRequestClosingStatusID string `bson:"pull_request_closing_status_id,omitempty"`

	Provenance string                      `bson:"provenance"`
	Capability productivity.ListCapability `bson:"capability,omitempty"`
	Version    uint64                      `bson:"version"`
	ArchivedAt *time.Time                  `bson:"archived_at"`
	CreatedAt  *time.Time                  `bson:"created_at"`
	UpdatedAt  *time.Time                  `bson:"updated_at"`
}
type spaceDTO struct {
	ID           string                    `bson:"id"`
	OwnerID      string                    `bson:"owner_id"`
	Name         string                    `bson:"name"`
	Description  string                    `bson:"description"`
	Icon         string                    `bson:"icon"`
	Color        string                    `bson:"color"`
	Order        int                       `bson:"order"`
	ItemOpenMode productivity.ItemOpenMode `bson:"item_open_mode,omitempty"`
	Slug         string                    `bson:"slug,omitempty"`
	Provenance   string                    `bson:"provenance"`
	Version      uint64                    `bson:"version"`
	ArchivedAt   *time.Time                `bson:"archived_at"`
	CreatedAt    *time.Time                `bson:"created_at"`
	UpdatedAt    *time.Time                `bson:"updated_at"`
}
type folderDTO struct {
	ID         string     `bson:"id"`
	OwnerID    string     `bson:"owner_id"`
	SpaceID    string     `bson:"space_id"`
	Name       string     `bson:"name"`
	Icon       string     `bson:"icon"`
	Color      string     `bson:"color"`
	Order      int        `bson:"order"`
	Slug       string     `bson:"slug,omitempty"`
	Provenance string     `bson:"provenance"`
	Version    uint64     `bson:"version"`
	ArchivedAt *time.Time `bson:"archived_at"`
	CreatedAt  *time.Time `bson:"created_at"`
	UpdatedAt  *time.Time `bson:"updated_at"`
}
type fieldDefinitionDTO struct {
	ID         string                 `bson:"id"`
	ListID     string                 `bson:"list_id"`
	OwnerID    string                 `bson:"owner_id"`
	Name       string                 `bson:"name"`
	Type       productivity.FieldType `bson:"type"`
	Order      int                    `bson:"order"`
	Default    *customValueDTO        `bson:"default"`
	Validation map[string]string      `bson:"validation"`
	Options    []string               `bson:"options"`
	Provenance string                 `bson:"provenance"`
	Version    uint64                 `bson:"version"`
	ArchivedAt *time.Time             `bson:"archived_at"`
	CreatedAt  *time.Time             `bson:"created_at"`
	UpdatedAt  *time.Time             `bson:"updated_at"`
}
