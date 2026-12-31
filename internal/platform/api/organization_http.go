package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/access"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/option"
	"girdra.dev/girdra/internal/productivity"
)

type organizationListBody struct {
	ID           string                      `json:"id"`
	OwnerID      string                      `json:"ownerId"`
	ItemPrefix   string                      `json:"itemPrefix"`
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	Domain       string                      `json:"domain"`
	Icon         string                      `json:"icon"`
	Color        string                      `json:"color"`
	Visibility   productivity.ListVisibility `json:"visibility"`
	SharedWith   []string                    `json:"sharedWith,omitempty"`
	Commands     []productivity.ListCommand  `json:"commands"`
	Statuses     []productivity.ListStatus   `json:"statuses"`
	StatusSets   []productivity.StatusSet    `json:"statusSets,omitempty"`
	SpaceID      string                      `json:"spaceId"`
	FolderID     string                      `json:"folderId"`
	Order        int                         `json:"order"`
	MaxItemDepth int                         `json:"maxItemDepth"`
	ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode"`

	PullRequestClosingStatusID string `json:"pullRequestClosingStatusId,omitempty"`

	Slug       string                      `json:"slug"                 doc:"Segment lisible de l'adresse ; vide, l'adresse utilise l'identifiant."`
	Capability productivity.ListCapability `json:"capability"`
	Provenance string                      `json:"provenance,omitempty"`
	Version    uint64                      `json:"version"`
	ArchivedAt *time.Time                  `json:"archivedAt"`
	CreatedAt  *time.Time                  `json:"createdAt"`
	UpdatedAt  *time.Time                  `json:"updatedAt"`
	Access     string                      `json:"access,omitempty"     doc:"Droit du membre connecté : read, edit, path quand seule une partie est partagée, views quand seules des vues le sont."`
}
type organizationItemBody struct {
	ID                   string                              `json:"id"`
	PublicID             string                              `json:"publicId"`
	ListID               string                              `json:"listId"`
	OwnerID              string                              `json:"ownerId"`
	Type                 string                              `json:"type"`
	Title                string                              `json:"title"`
	Description          string                              `json:"description"`
	Status               string                              `json:"status"`
	Order                int                                 `json:"order"`
	ParentID             string                              `json:"parentId,omitempty"`
	ParentType           string                              `json:"parentType,omitempty"`
	Depth                int                                 `json:"depth"`
	IsParent             bool                                `json:"isParent"`
	DueAt                *time.Time                          `json:"dueAt"`
	CompletedAt          *time.Time                          `json:"completedAt"`
	Owner                string                              `json:"owner"`
	Assignees            []string                            `json:"assignees,omitempty"         doc:"Membres assignés, par identifiant ; owner pour le propriétaire."`
	Resource             *productivity.ResourceRef           `json:"sourceRef,omitempty"`
	Source               *productivity.ResolvedSource        `json:"source,omitempty"`
	Priority             string                              `json:"priority,omitempty"`
	Tags                 []string                            `json:"tags,omitempty"`
	Fields               map[string]productivity.CustomValue `json:"fields"`
	ShowPullRequestBadge bool                                `json:"showPullRequestBadge"`
	Checklists           []productivity.Checklist            `json:"checklists,omitempty"`
	ChecklistProgress    *productivity.ChecklistProgress     `json:"checklistProgress,omitempty" doc:"Lignes cochées sur le total des checklists ; absent sans checklist."`
	// Access is the permission of a member on the item; empty for administrators.
	Access string `json:"access,omitempty" enum:"read,edit" doc:"Droit du membre connecté ; absent pour un administrateur."`
	// AccessPath marks a parent row shown only to lead to a shared item.
	AccessPath bool       `json:"accessPath,omitempty" doc:"Ligne parente montrée seulement comme chemin vers un élément partagé."`
	Version    uint64     `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt"`
	CreatedAt  *time.Time `json:"createdAt"`
	UpdatedAt  *time.Time `json:"updatedAt"`
}
type fieldDefinitionBody struct {
	ID         string                    `json:"id"`
	ListID     string                    `json:"listId"`
	OwnerID    string                    `json:"ownerId"`
	Name       string                    `json:"name"`
	Type       productivity.FieldType    `json:"type"`
	Order      int                       `json:"order"`
	Default    *productivity.CustomValue `json:"default,omitempty"`
	Validation map[string]string         `json:"validation,omitempty"`
	Options    []string                  `json:"options,omitempty"`
	Provenance string                    `json:"provenance,omitempty"`
	Version    uint64                    `json:"version"`
	ArchivedAt *time.Time                `json:"archivedAt"`
	CreatedAt  *time.Time                `json:"createdAt"`
	UpdatedAt  *time.Time                `json:"updatedAt"`
}
type organizationListInput struct {
	Body struct {
		Name         string                      `json:"name"`
		ItemPrefix   string                      `json:"itemPrefix,omitempty"`
		Description  string                      `json:"description,omitempty"`
		Domain       string                      `json:"domain,omitempty"`
		Icon         string                      `json:"icon,omitempty"`
		Color        string                      `json:"color,omitempty"`
		Visibility   productivity.ListVisibility `json:"visibility,omitempty"`
		SharedWith   []string                    `json:"sharedWith,omitempty"`
		Commands     []productivity.ListCommand  `json:"commands,omitempty"`
		Statuses     []productivity.ListStatus   `json:"statuses,omitempty"`
		StatusSets   []productivity.StatusSet    `json:"statusSets,omitempty"`
		SpaceID      string                      `json:"spaceId,omitempty"`
		FolderID     string                      `json:"folderId,omitempty"`
		Order        int                         `json:"order,omitempty"`
		MaxItemDepth int                         `json:"maxItemDepth,omitempty"`
		ItemOpenMode productivity.ItemOpenMode   `json:"itemOpenMode,omitempty"`
		Slug         string                      `json:"slug,omitempty"`

		PullRequestClosingStatusID string `json:"pullRequestClosingStatusId,omitempty"`
	}
}
type organizationListUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name          string                      `json:"name"`
		ItemPrefix    *string                     `json:"itemPrefix,omitempty"`
		Description   string                      `json:"description"`
		Domain        string                      `json:"domain"`
		Icon          string                      `json:"icon"`
		Color         string                      `json:"color"`
		Visibility    productivity.ListVisibility `json:"visibility"`
		SharedWith    []string                    `json:"sharedWith"`
		Commands      []productivity.ListCommand  `json:"commands,omitempty"`
		Statuses      []productivity.ListStatus   `json:"statuses,omitempty"`
		StatusSets    []productivity.StatusSet    `json:"statusSets,omitempty"`
		StatusMapping map[string]string           `json:"statusMapping,omitempty"`
		ItemOpenMode  productivity.ItemOpenMode   `json:"itemOpenMode,omitempty"`

		PullRequestClosingStatusID *string `json:"pullRequestClosingStatusId,omitempty"`
		MaxItemDepth               *int    `json:"maxItemDepth,omitempty"`
		Slug                       *string `json:"slug,omitempty" doc:"Absent pour conserver l'adresse ; vide pour revenir à l'identifiant."`
		Version                    uint64  `json:"version"`
	}
}
type organizationItemCreateBody struct {
	Type                 string                              `json:"type"`
	ItemPrefix           string                              `json:"itemPrefix,omitempty"`
	Title                string                              `json:"title"`
	Description          string                              `json:"description,omitempty"`
	Status               string                              `json:"status,omitempty"`
	Order                int                                 `json:"order,omitempty"`
	ParentID             string                              `json:"parentId,omitempty"`
	DueAt                *time.Time                          `json:"dueAt,omitempty"`
	CompletedAt          *time.Time                          `json:"completedAt,omitempty"`
	Owner                string                              `json:"owner,omitempty"`
	Assignees            []string                            `json:"assignees,omitempty"            maxItems:"20"`
	Resource             *productivity.ResourceRef           `json:"sourceRef,omitempty"`
	LegacyResource       *productivity.ResourceRef           `json:"resource,omitempty"`
	Priority             *string                             `json:"priority,omitempty"`
	Tags                 *[]string                           `json:"tags,omitempty"`
	Fields               map[string]productivity.CustomValue `json:"fields,omitempty"`
	ShowPullRequestBadge *bool                               `json:"showPullRequestBadge,omitempty"`
	Checklists           []productivity.Checklist            `json:"checklists,omitempty"`
	IdempotencyKey       string                              `json:"idempotencyKey,omitempty"                     maxLength:"200"`
}

type organizationItemInput struct {
	ListID string `query:"listId"`
	Body   organizationItemCreateBody
}
type organizationItemUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		ListID               string                              `json:"listId"`
		Type                 string                              `json:"type"`
		Title                string                              `json:"title"`
		Description          *string                             `json:"description,omitempty"          doc:"Absente pour conserver la description enregistrée (liste allégée) ; vide pour l’effacer."`
		Status               string                              `json:"status"`
		Order                int                                 `json:"order"`
		ParentID             string                              `json:"parentId,omitempty"`
		DueAt                *time.Time                          `json:"dueAt"`
		CompletedAt          *time.Time                          `json:"completedAt"`
		Owner                string                              `json:"owner"`
		Assignees            []string                            `json:"assignees,omitempty"            maxItems:"20" doc:"Absent pour conserver les membres assignés ; vide pour les retirer."`
		Resource             *productivity.ResourceRef           `json:"sourceRef,omitempty"`
		LegacyResource       *productivity.ResourceRef           `json:"resource,omitempty"`
		Priority             *string                             `json:"priority,omitempty"`
		Tags                 *[]string                           `json:"tags,omitempty"`
		Fields               map[string]productivity.CustomValue `json:"fields"`
		ShowPullRequestBadge *bool                               `json:"showPullRequestBadge,omitempty"`
		Checklists           []productivity.Checklist            `json:"checklists,omitempty" doc:"Absent pour conserver les checklists ; liste vide pour les retirer."`
		Version              uint64                              `json:"version"`
	}
}
type organizationItemBulkUpdateInput struct {
	Body struct {
		ListID  string                     `json:"listId"`
		Items   []productivity.ItemVersion `json:"items" minItems:"1" maxItems:"1000"`
		Changes struct {
			Type        *string                              `json:"type,omitempty"`
			Title       *string                              `json:"title,omitempty"`
			Description *string                              `json:"description,omitempty"`
			Status      *string                              `json:"status,omitempty"`
			Owner       *string                              `json:"owner,omitempty"`
			DueAt       *time.Time                           `json:"dueAt,omitempty"`
			ClearDueAt  bool                                 `json:"clearDueAt,omitempty"`
			Fields      map[string]*productivity.CustomValue `json:"fields,omitempty"`
		} `json:"changes"`
	}
}
type organizationItemVersionBody struct {
	ID          string     `json:"id"`
	Version     uint64     `json:"version"`
	Order       int        `json:"order"`
	CompletedAt *time.Time `json:"completedAt"`
}
type organizationItemBulkUpdateOutput struct {
	Body struct {
		Items  []organizationItemVersionBody `json:"items"`
		Reload bool                          `json:"reload,omitempty"`
	}
}
type organizationItemParentInput struct {
	ID   string `path:"id"`
	Body struct {
		Version  uint64 `json:"version"`
		ParentID string `json:"parentId,omitempty"`
	}
}
type fieldInput struct {
	ListID string `query:"listId"`
	Body   struct {
		Name       string                    `json:"name"`
		Type       productivity.FieldType    `json:"type"`
		Order      int                       `json:"order"`
		Default    *productivity.CustomValue `json:"default,omitempty"`
		Validation map[string]string         `json:"validation,omitempty"`
		Options    []string                  `json:"options,omitempty"`
	}
}
type fieldUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		ListID     string                    `json:"listId"`
		Name       string                    `json:"name"`
		Type       productivity.FieldType    `json:"type"`
		Order      int                       `json:"order"`
		Default    *productivity.CustomValue `json:"default,omitempty"`
		Validation map[string]string         `json:"validation,omitempty"`
		Options    []string                  `json:"options,omitempty"`
		Version    uint64                    `json:"version"`
	}
}
type organizationListQuery struct {
	Archived string `query:"archived" enum:"true,false"`
	Domain   string `query:"domain"`
	ListID   string `query:"listId"`
}
type organizationItemsQuery struct {
	ListID        string `query:"listId"`
	Archived      string `query:"archived"      enum:"true,false"`
	HasParent     string `query:"hasParent"     enum:"true,false"`
	IsParent      string `query:"isParent"      enum:"true,false"`
	ParentID      string `query:"parentId"`
	ParentType    string `query:"parentType"`
	Depth         string `query:"depth"`
	DescendantsOf string `query:"descendantsOf"`
	Summary       string `query:"summary"       enum:"true,false" doc:"true : omet la description, souvent la plus grande partie de la réponse. Elle se lit avec GET /items/{id}."`
}
type organizationViewTotalsInput struct {
	Body struct {
		ListID  string   `json:"listId"`
		ItemIDs []string `json:"itemIds" maxItems:"10000"`
		Columns []string `json:"columns" maxItems:"40"`
		GroupBy string   `json:"groupBy,omitempty"`
	}
}

type relationChoicesQuery struct {
	Domain string `query:"domain" enum:"maintenance,referentiel,budgets,patrimony,item"`
	Query  string `query:"q"                                                            maxLength:"100"`
}
type relationChoice struct {
	Domain    string `json:"domain"`
	ID        string `json:"id"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Archived  bool   `json:"archived"`
}
type relationChoicesOutput struct{ Body []relationChoice }

//nolint:gocognit // Each supported relation domain has distinct access rules.
func (h *Handler) listRelationChoices(ctx context.Context, in *relationChoicesQuery) (*relationChoicesOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	query := strings.ToLower(strings.TrimSpace(in.Query))
	if len([]rune(query)) < 2 {
		return &relationChoicesOutput{Body: []relationChoice{}}, nil
	}

	const limit = 50

	out := make([]relationChoice, 0, limit)
	add := func(id, label string) {
		if len(out) < limit && strings.Contains(strings.ToLower(label), query) {
			out = append(out, relationChoice{Domain: in.Domain, ID: id, Label: label, Available: true})
		}
	}

	switch in.Domain {
	case "item":
		values, e := h.organization.SearchRelationChoiceItems(ctx, owner, query, limit)
		if e != nil {
			return nil, problem(e)
		}

		for _, value := range values {
			label := value.Title
			if value.PublicID != "" {
				label = value.PublicID + " · " + value.Title
			}

			add(value.ID, label)
		}
	case "referentiel":
		values, e := h.options.List(ctx, option.Filter{Active: boolPointer(true)})
		if e != nil {
			return nil, problem(e)
		}

		for _, value := range values {
			if value.Active && !value.IsArchived() {
				add(value.ID, value.Label)
			}
		}
	default:
		return nil, problem(domain.ErrInvalid)
	}

	return &relationChoicesOutput{Body: out}, nil
}

func boolPointer(value bool) *bool { return &value }

type organizationListOutput[T any] struct{ Body T }

func itemSourceRef(sourceRef, legacy *productivity.ResourceRef) *productivity.ResourceRef {
	if sourceRef != nil {
		return sourceRef
	}

	return legacy
}

func organizationListBodyOf(v productivity.OrganizationList) organizationListBody {
	return organizationListBody{
		v.ID,
		v.OwnerID,
		productivity.ListItemPrefix(v),
		v.Name,
		v.Description,
		v.Domain,
		v.Icon,
		v.Color,
		v.Visibility,
		v.SharedWith,
		v.Commands,
		v.EffectiveStatuses(),
		v.StatusSets,
		v.SpaceID,
		v.FolderID,
		v.Order,
		v.MaxItemDepth,
		v.ItemOpenMode,
		v.PullRequestClosingStatusID,
		v.Slug,
		v.Capability,
		v.Provenance,
		v.Version,
		v.ArchivedAt,
		&v.CreatedAt,
		&v.UpdatedAt,
		"",
	}
}

// Standard properties and the legacy field projection share one validation path.
func withStandardProperties(
	fields map[string]productivity.CustomValue,
	listID string,
	priority *string,
	tags *[]string,
) map[string]productivity.CustomValue {
	if fields == nil {
		fields = map[string]productivity.CustomValue{}
	}

	if priority != nil {
		key := productivity.StandardPriorityFieldID(listID)
		if *priority == "" {
			delete(fields, key)
		} else {
			fields[key] = productivity.CustomValue{Type: productivity.FieldSelect, Option: *priority}
		}
	}

	if tags != nil {
		key := productivity.StandardTagsFieldID(listID)
		if len(*tags) == 0 {
			delete(fields, key)
		} else {
			fields[key] = productivity.CustomValue{Type: productivity.FieldTags, Options: *tags}
		}
	}

	return fields
}

func organizationItemBodyOf(v productivity.Item) organizationItemBody {
	priority := v.Fields[productivity.StandardPriorityFieldID(v.ListID)].Option
	tags := v.Fields[productivity.StandardTagsFieldID(v.ListID)].Options

	return organizationItemBody{
		ID: v.ID, PublicID: v.PublicID, ListID: v.ListID, OwnerID: v.OwnerID,
		Priority: priority, Tags: tags,
		Type: v.Type, Title: v.Title, Description: v.Description, Status: v.Status,
		Order: v.Order, ParentID: v.ParentID, ParentType: v.ParentType, Depth: v.Depth,
		IsParent: v.IsParent, DueAt: v.DueAt, CompletedAt: v.CompletedAt, Owner: v.Owner,
		Assignees: v.Assignees, Resource: v.Resource, Source: v.Source, Fields: v.Fields,
		ShowPullRequestBadge: v.ShowPullRequestBadge,
		Checklists:           v.Checklists, ChecklistProgress: checklistProgressOf(v.Checklists),
		Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: &v.CreatedAt, UpdatedAt: &v.UpdatedAt,
	}
}

func checklistProgressOf(checklists []productivity.Checklist) *productivity.ChecklistProgress {
	progress := productivity.ChecklistProgressOf(checklists)
	if progress.Total == 0 {
		return nil
	}

	return &progress
}

func boolOrDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}

	return *value
}

func stringOrDefault(value *string, fallback string) string {
	if value == nil {
		return fallback
	}

	return *value
}

func fieldBodyOf(v productivity.FieldDefinition) fieldDefinitionBody {
	return fieldDefinitionBody{
		ID: v.ID, ListID: v.ListID, OwnerID: v.OwnerID, Name: v.Name, Type: v.Type,
		Order: v.Order, Default: v.Default, Validation: v.Validation, Options: v.Options,
		Provenance: v.Provenance, Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: &v.CreatedAt, UpdatedAt: &v.UpdatedAt,
	}
}

func (h *Handler) listOrganizationLists(
	ctx context.Context,
	in *organizationListQuery,
) (*organizationListOutput[[]organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	archived, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	values, err := h.organization.ListLists(
		ctx,
		owner,
		productivity.OrganizationFilter{Archived: archived, Domain: in.Domain},
	)
	if err != nil {
		return nil, problem(err)
	}

	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]organizationListBody, 0, len(values))

	for i := range values {
		if !scope.ListVisible(values[i].ID) {
			continue
		}

		body := organizationListBodyOf(values[i])
		if !scope.Full() {
			body.Access = string(scope.ListPermission(values[i].ID))
			if body.Access == "" {
				body.Access = "path"
				if scope.ViewsOnly(values[i].ID) {
					body.Access = "views"
				}
			}
		}

		out = append(out, body)
	}

	return &organizationListOutput[[]organizationListBody]{out}, nil
}

func (h *Handler) createOrganizationList(
	ctx context.Context,
	in *organizationListInput,
) (*organizationListOutput[organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.organization.CreateList(
		ctx,
		owner,
		productivity.OrganizationList{
			Name:         b.Name,
			ItemPrefix:   b.ItemPrefix,
			Description:  b.Description,
			Domain:       b.Domain,
			Icon:         b.Icon,
			Color:        b.Color,
			Visibility:   b.Visibility,
			SharedWith:   b.SharedWith,
			Commands:     b.Commands,
			Statuses:     b.Statuses,
			StatusSets:   b.StatusSets,
			SpaceID:      b.SpaceID,
			FolderID:     b.FolderID,
			Order:        b.Order,
			MaxItemDepth: b.MaxItemDepth,
			ItemOpenMode: b.ItemOpenMode,
			Slug:         b.Slug,

			PullRequestClosingStatusID: b.PullRequestClosingStatusID,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationListBody]{organizationListBodyOf(v)}, nil
}

//nolint:dupl // Organization and saved-view updates intentionally map separate transport DTOs.
func (h *Handler) updateOrganizationList(
	ctx context.Context,
	in *organizationListUpdateInput,
) (*organizationListOutput[organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	update := productivity.OrganizationList{
		ID:            in.ID,
		OwnerID:       owner,
		Name:          b.Name,
		Description:   b.Description,
		Domain:        b.Domain,
		Icon:          b.Icon,
		Color:         b.Color,
		Visibility:    b.Visibility,
		SharedWith:    b.SharedWith,
		Commands:      b.Commands,
		Statuses:      b.Statuses,
		StatusSets:    b.StatusSets,
		StatusMapping: b.StatusMapping,
		ItemOpenMode:  b.ItemOpenMode,
		Version:       b.Version,
	}
	if b.ItemPrefix != nil {
		update.ItemPrefix, update.ItemPrefixSet = *b.ItemPrefix, true
	}

	if b.PullRequestClosingStatusID != nil {
		update.PullRequestClosingStatusID = *b.PullRequestClosingStatusID
		update.PullRequestClosingStatusSet = true
	}

	if b.MaxItemDepth != nil {
		update.MaxItemDepth = *b.MaxItemDepth
		update.MaxItemDepthSet = true
	}

	if b.Slug != nil {
		update.Slug, update.SlugSet = *b.Slug, true
	}

	v, err := h.organization.UpdateList(ctx, update)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationListBody]{organizationListBodyOf(v)}, nil
}

func (h *Handler) archiveOrganizationList(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.ArchiveList(ctx, owner, in.ID, in.Body.Version, false)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationListBody]{organizationListBodyOf(v)}, nil
}

func (h *Handler) restoreOrganizationList(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.ArchiveList(ctx, owner, in.ID, in.Body.Version, true)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationListBody]{organizationListBodyOf(v)}, nil
}

func (h *Handler) createOrganizationItem(
	ctx context.Context,
	in *organizationItemInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	if b.Priority != nil || b.Tags != nil {
		b.Fields = withStandardProperties(b.Fields, in.ListID, b.Priority, b.Tags)
	}

	if err = h.requireCreatePermission(ctx, owner, in.ListID, b.ParentID); err != nil {
		return nil, problem(err)
	}

	fingerprint, replay, found, err := h.lookupOrganizationItemCreateReplay(
		ctx, owner, in.ListID, b,
	)
	if err != nil {
		return nil, problem(err)
	}

	if found {
		return replay, nil
	}

	v, err := h.organization.CreateItem(
		ctx,
		owner,
		in.ListID,
		productivity.Item{
			Type:                   b.Type,
			ItemPrefix:             b.ItemPrefix,
			Title:                  b.Title,
			Description:            b.Description,
			Status:                 b.Status,
			Order:                  b.Order,
			ParentID:               b.ParentID,
			DueAt:                  b.DueAt,
			CompletedAt:            b.CompletedAt,
			Owner:                  b.Owner,
			Assignees:              b.Assignees,
			Resource:               itemSourceRef(b.Resource, b.LegacyResource),
			Fields:                 b.Fields,
			ShowPullRequestBadge:   boolOrDefault(b.ShowPullRequestBadge, true),
			Checklists:             b.Checklists,
			IdempotencyKey:         b.IdempotencyKey,
			IdempotencyFingerprint: fingerprint,
		},
	)
	if err != nil {
		replay, replayErr := h.recoverConcurrentOrganizationItemCreate(
			ctx, owner, in.ListID, b, fingerprint, err,
		)
		if replayErr != nil {
			return nil, problem(replayErr)
		}

		return replay, nil
	}

	return &organizationListOutput[organizationItemBody]{organizationItemBodyOf(v)}, nil
}

func (h *Handler) lookupOrganizationItemCreateReplay(
	ctx context.Context,
	owner, listID string,
	body organizationItemCreateBody,
) (string, *organizationListOutput[organizationItemBody], bool, error) {
	if body.IdempotencyKey == "" {
		return "", nil, false, nil
	}

	if strings.TrimSpace(body.IdempotencyKey) != body.IdempotencyKey {
		return "", nil, false, domain.ErrInvalid
	}

	fingerprint, err := organizationItemCreateFingerprint(body)
	if err != nil {
		return "", nil, false, domain.ErrInvalid
	}

	replay, found, err := h.itemCreateReplay(
		ctx, owner, listID, body.IdempotencyKey, fingerprint,
	)

	return fingerprint, replay, found, err
}

func (h *Handler) itemCreateReplay(
	ctx context.Context,
	owner, listID, key, fingerprint string,
) (*organizationListOutput[organizationItemBody], bool, error) {
	existing, found, err := h.findItemByIdempotencyKey(ctx, owner, listID, key)
	if err != nil || !found {
		return nil, found, err
	}

	if existing.IdempotencyFingerprint == "" || existing.IdempotencyFingerprint != fingerprint {
		return nil, false, domain.ErrConflict
	}

	return &organizationListOutput[organizationItemBody]{organizationItemBodyOf(existing)}, true, nil
}

func (h *Handler) recoverConcurrentOrganizationItemCreate(
	ctx context.Context,
	owner, listID string,
	body organizationItemCreateBody,
	fingerprint string,
	createErr error,
) (*organizationListOutput[organizationItemBody], error) {
	if body.IdempotencyKey == "" || !errors.Is(createErr, domain.ErrConflict) {
		return nil, createErr
	}

	replay, found, lookupErr := h.itemCreateReplay(
		ctx, owner, listID, body.IdempotencyKey, fingerprint,
	)
	if lookupErr != nil {
		return nil, createErr
	}

	if !found {
		return nil, createErr
	}

	return replay, nil
}

func organizationItemCreateFingerprint(body organizationItemCreateBody) (string, error) {
	fields := body.Fields
	if fields == nil {
		fields = map[string]productivity.CustomValue{}
	}

	utc := func(value *time.Time) *time.Time {
		if value == nil {
			return nil
		}

		result := value.UTC()

		return &result
	}
	intent := struct {
		Type                 string
		ItemPrefix           string
		Title                string
		Description          string
		Status               string
		Order                int
		ParentID             string
		DueAt                *time.Time
		CompletedAt          *time.Time
		Owner                string
		Resource             *productivity.ResourceRef
		Fields               map[string]productivity.CustomValue
		ShowPullRequestBadge bool
		Checklists           []productivity.Checklist `json:"checklists,omitempty"`
	}{
		Type:                 body.Type,
		ItemPrefix:           body.ItemPrefix,
		Title:                body.Title,
		Description:          body.Description,
		Status:               body.Status,
		Order:                body.Order,
		ParentID:             body.ParentID,
		DueAt:                utc(body.DueAt),
		CompletedAt:          utc(body.CompletedAt),
		Owner:                body.Owner,
		Resource:             itemSourceRef(body.Resource, body.LegacyResource),
		Fields:               fields,
		ShowPullRequestBadge: boolOrDefault(body.ShowPullRequestBadge, true),
		Checklists:           body.Checklists,
	}

	encoded, err := json.Marshal(intent)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(encoded)

	return hex.EncodeToString(sum[:]), nil
}

func (h *Handler) findItemByIdempotencyKey(
	ctx context.Context,
	owner, listID, key string,
) (productivity.Item, bool, error) {
	item, err := h.organization.GetItemByIdempotencyKey(ctx, owner, listID, key)
	if errors.Is(err, domain.ErrNotFound) {
		return productivity.Item{}, false, nil
	}

	if err != nil {
		return productivity.Item{}, false, err
	}

	return item, true, nil
}

func (h *Handler) bulkUpdateOrganizationItems(
	ctx context.Context,
	in *organizationItemBulkUpdateInput,
) (*organizationItemBulkUpdateOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	changes := productivity.ItemBulkChanges{
		Type:        in.Body.Changes.Type,
		Title:       in.Body.Changes.Title,
		Description: in.Body.Changes.Description,
		Status:      in.Body.Changes.Status,
		Owner:       in.Body.Changes.Owner,
		DueAt:       in.Body.Changes.DueAt,
		DueAtSet:    in.Body.Changes.DueAt != nil || in.Body.Changes.ClearDueAt,
		Fields:      in.Body.Changes.Fields,
	}
	if in.Body.Changes.ClearDueAt {
		changes.DueAt = nil
	}

	if in.Body.Changes.ClearDueAt && h.itemCompletion != nil {
		for _, target := range in.Body.Items {
			hasRecurrence, recurrenceErr := h.itemCompletion.HasActiveRecurrence(ctx, owner, target.ID)
			if recurrenceErr != nil {
				return nil, problem(recurrenceErr)
			}

			if hasRecurrence {
				return nil, problem(fmt.Errorf(
					"%w: une tâche récurrente doit conserver une échéance", domain.ErrInvalid,
				))
			}
		}
	}

	results, err := h.organization.BulkUpdateItems(ctx, owner, in.Body.ListID, in.Body.Items, changes)
	if err != nil {
		return nil, problem(err)
	}

	output := &organizationItemBulkUpdateOutput{}

	output.Body.Items = make([]organizationItemVersionBody, 0, len(results))
	for _, result := range results {
		updated := result.Updated
		if h.itemCompletion != nil && changes.DueAtSet {
			if err := h.itemCompletion.SyncDueDate(ctx, owner, result.Before, updated); err != nil {
				return nil, problem(err)
			}
		}

		updated, err = h.applyItemStatusTransition(ctx, owner, result.Before, updated)
		if err != nil {
			return nil, problem(err)
		}

		updated, err = h.applyStatusRecurrence(ctx, owner, result.Before, updated)
		if err != nil {
			return nil, problem(err)
		}

		if updated.Version != result.Updated.Version {
			output.Body.Reload = true
		}

		output.Body.Items = append(output.Body.Items, organizationItemVersionBody{
			ID: updated.ID, Version: updated.Version, Order: updated.Order, CompletedAt: updated.CompletedAt,
		})
	}

	return output, nil
}

func (h *Handler) updateOrganizationItem(
	ctx context.Context,
	in *organizationItemUpdateInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	current, scope, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionEdit)
	if err != nil {
		return nil, problem(err)
	}

	if b.ListID != current.ListID && scope.ListPermission(b.ListID) != access.PermissionEdit {
		return nil, problem(domain.ErrForbidden)
	}

	if h.itemCompletion != nil && current.DueAt != nil && b.DueAt == nil {
		hasRecurrence, recurrenceErr := h.itemCompletion.HasActiveRecurrence(ctx, owner, current.ID)
		if recurrenceErr != nil {
			return nil, problem(recurrenceErr)
		}

		if hasRecurrence {
			return nil, problem(fmt.Errorf(
				"%w: une tâche récurrente doit conserver une échéance", domain.ErrInvalid,
			))
		}
	}

	if b.Priority != nil || b.Tags != nil {
		b.Fields = withStandardProperties(b.Fields, b.ListID, b.Priority, b.Tags)
	}

	update := productivity.Item{
		ID:                   in.ID,
		ListID:               b.ListID,
		OwnerID:              owner,
		Type:                 b.Type,
		Title:                b.Title,
		Description:          stringOrDefault(b.Description, current.Description),
		Status:               b.Status,
		Order:                b.Order,
		ParentID:             b.ParentID,
		DueAt:                b.DueAt,
		CompletedAt:          b.CompletedAt,
		Owner:                b.Owner,
		Assignees:            b.Assignees,
		Resource:             itemSourceRef(b.Resource, b.LegacyResource),
		Fields:               b.Fields,
		ShowPullRequestBadge: boolOrDefault(b.ShowPullRequestBadge, current.ShowPullRequestBadge),
		Checklists:           b.Checklists,
		Version:              b.Version,
	}

	v, err := h.organization.UpdateItem(ctx, update)
	if err != nil {
		return nil, problem(err)
	}

	if h.itemCompletion != nil {
		if err := h.itemCompletion.SyncDueDate(ctx, owner, current, v); err != nil {
			return nil, problem(err)
		}
	}

	v, err = h.applyStatusRecurrence(ctx, owner, current, v)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{presentItem(scope, v)}, nil
}

func (h *Handler) applyStatusRecurrence(
	ctx context.Context,
	owner string,
	current, updated productivity.Item,
) (productivity.Item, error) {
	if h.itemCompletion == nil || current.Status == updated.Status {
		return updated, nil
	}

	list, err := h.organization.GetList(ctx, owner, updated.ListID)
	if err != nil {
		return productivity.Item{}, err
	}

	if !productivity.IsFinalStatus(list.EffectiveStatuses(), updated.Status) ||
		productivity.IsFinalStatus(list.EffectiveStatuses(), current.Status) {
		return updated, nil
	}

	hasRecurrence, err := h.itemCompletion.HasCompletionRecurrence(ctx, owner, updated.ID)
	if err != nil || !hasRecurrence {
		return updated, err
	}

	occurredAt := time.Time{}
	if updated.CompletedAt != nil {
		occurredAt = *updated.CompletedAt
	}

	return h.itemCompletion.CompleteExistingForStatus(ctx, owner, current, updated, occurredAt)
}

func (h *Handler) applyItemStatusTransition(
	ctx context.Context,
	owner string,
	before, updated productivity.Item,
) (productivity.Item, error) {
	if h.itemCompletion == nil {
		return updated, nil
	}

	item, _, err := h.itemCompletion.ApplyStatusTransition(ctx, owner, before, updated)

	return item, err
}

func (h *Handler) setOrganizationItemParent(
	ctx context.Context,
	in *organizationItemParentInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	item, err := h.organization.SetItemParent(ctx, owner, in.ID, in.Body.ParentID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{organizationItemBodyOf(item)}, nil
}

func (h *Handler) listOrganizationFields(
	ctx context.Context,
	in *organizationListQuery,
) (*organizationListOutput[[]fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	listID := in.ListID

	archived, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	if listID != "" && !scope.ListVisible(listID) {
		return nil, problem(domain.ErrNotFound)
	}

	values, err := h.organization.ListFields(ctx, owner, listID, productivity.OrganizationFilter{Archived: archived})
	if err != nil {
		return nil, problem(err)
	}

	out := make([]fieldDefinitionBody, 0, len(values))

	for i := range values {
		if values[i].ListID != "" && !scope.ListVisible(values[i].ListID) {
			continue
		}

		out = append(out, fieldBodyOf(values[i]))
	}

	return &organizationListOutput[[]fieldDefinitionBody]{out}, nil
}

func (h *Handler) createOrganizationField(
	ctx context.Context,
	in *fieldInput,
) (*organizationListOutput[fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	value, err := h.organization.CreateField(
		ctx,
		owner,
		in.ListID,
		productivity.FieldDefinition{
			Name:       b.Name,
			Type:       b.Type,
			Order:      b.Order,
			Default:    b.Default,
			Validation: b.Validation,
			Options:    b.Options,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[fieldDefinitionBody]{fieldBodyOf(value)}, nil
}

func (h *Handler) updateOrganizationField(
	ctx context.Context,
	in *fieldUpdateInput,
) (*organizationListOutput[fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	value, err := h.organization.UpdateField(
		ctx,
		productivity.FieldDefinition{
			ID:         in.ID,
			ListID:     b.ListID,
			OwnerID:    owner,
			Name:       b.Name,
			Type:       b.Type,
			Order:      b.Order,
			Default:    b.Default,
			Validation: b.Validation,
			Options:    b.Options,
			Version:    b.Version,
		},
	)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[fieldDefinitionBody]{fieldBodyOf(value)}, nil
}

func (h *Handler) listOrganizationItems(
	ctx context.Context,
	in *organizationItemsQuery,
) (*organizationListOutput[[]organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	archived, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	hasParent, err := optionalBool(in.HasParent)
	if err != nil {
		return nil, problem(err)
	}

	isParent, err := optionalBool(in.IsParent)
	if err != nil {
		return nil, problem(err)
	}

	summary, err := optionalBool(in.Summary)
	if err != nil {
		return nil, problem(err)
	}

	var depth *int

	if in.Depth != "" {
		value, parseErr := strconv.Atoi(in.Depth)
		if parseErr != nil || value < 0 {
			return nil, problem(domain.ErrInvalid)
		}

		depth = &value
	}

	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	if !scope.Full() && !scope.ListVisible(in.ListID) {
		return nil, problem(domain.ErrNotFound)
	}

	values, err := h.organization.ListItems(ctx, owner, in.ListID, productivity.OrganizationFilter{
		Archived: archived, HasParent: hasParent, IsParent: isParent, ParentID: in.ParentID,
		ParentType: in.ParentType, Depth: depth, DescendantsOf: in.DescendantsOf,
	})
	if err != nil {
		return nil, problem(err)
	}

	out := make([]organizationItemBody, 0, len(values))

	for i := range values {
		if !scope.ItemVisible(values[i]) {
			continue
		}

		body := presentItem(scope, values[i])
		if summary != nil && *summary {
			// La description est la plus grande partie de la réponse et aucune vue de liste
			// ne l’affiche : elle se lit avec GET /items/{id}.
			body.Description = ""
		}

		out = append(out, body)
	}

	return &organizationListOutput[[]organizationItemBody]{out}, nil
}

func (h *Handler) organizationViewTotals(
	ctx context.Context,
	in *organizationViewTotalsInput,
) (*organizationListOutput[productivity.ViewTotals], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	items, err := h.organization.ListItems(ctx, owner, in.Body.ListID, productivity.OrganizationFilter{})
	if err != nil {
		return nil, problem(err)
	}

	totals, err := productivity.AggregateViewAmounts(items, in.Body.ItemIDs, in.Body.Columns, in.Body.GroupBy)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[productivity.ViewTotals]{totals}, nil
}

func (h *Handler) getOrganizationItem(
	ctx context.Context,
	in *idInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, scope, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionNone)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{presentItem(scope, value)}, nil
}

func (h *Handler) archiveOrganizationItem(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	_, scope, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionEdit)
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.ArchiveItem(ctx, owner, in.ID, in.Body.Version, false)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{presentItem(scope, value)}, nil
}

func (h *Handler) restoreOrganizationItem(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[organizationItemBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	_, scope, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionEdit)
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.ArchiveItem(ctx, owner, in.ID, in.Body.Version, true)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationItemBody]{presentItem(scope, value)}, nil
}

func (h *Handler) getOrganizationField(
	ctx context.Context,
	in *idInput,
) (*organizationListOutput[fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.GetField(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[fieldDefinitionBody]{fieldBodyOf(value)}, nil
}

func (h *Handler) archiveOrganizationField(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.ArchiveField(ctx, owner, in.ID, in.Body.Version, false)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[fieldDefinitionBody]{fieldBodyOf(value)}, nil
}

func (h *Handler) restoreOrganizationField(
	ctx context.Context,
	in *versionInput,
) (*organizationListOutput[fieldDefinitionBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, err := h.organization.ArchiveField(ctx, owner, in.ID, in.Body.Version, true)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[fieldDefinitionBody]{fieldBodyOf(value)}, nil
}
