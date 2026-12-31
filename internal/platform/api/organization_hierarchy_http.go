package api

import (
	"context"
	"time"

	"girdra.dev/girdra/internal/productivity"
)

type spaceBody struct {
	ID           string                    `json:"id"`
	OwnerID      string                    `json:"ownerId"`
	Name         string                    `json:"name"`
	Description  string                    `json:"description"`
	Icon         string                    `json:"icon"`
	Color        string                    `json:"color"`
	Order        int                       `json:"order"`
	ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode"`
	Slug         string                    `json:"slug"`
	Version      uint64                    `json:"version"`
	ArchivedAt   *time.Time                `json:"archivedAt"`
	CreatedAt    *time.Time                `json:"createdAt"`
	UpdatedAt    *time.Time                `json:"updatedAt"`
}

type folderBody struct {
	ID         string     `json:"id"`
	OwnerID    string     `json:"ownerId"`
	SpaceID    string     `json:"spaceId"`
	Name       string     `json:"name"`
	Icon       string     `json:"icon"`
	Color      string     `json:"color"`
	Order      int        `json:"order"`
	Slug       string     `json:"slug"`
	Version    uint64     `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt"`
	CreatedAt  *time.Time `json:"createdAt"`
	UpdatedAt  *time.Time `json:"updatedAt"`
}

type hierarchyQuery struct {
	Archived string `query:"archived" enum:"true,false"`
}

type hierarchyOrderTargetInput struct {
	ID      string `json:"id"`
	Version uint64 `json:"version" minimum:"1"`
	Order   int    `json:"order"   minimum:"0"`
}

type hierarchyReorderInput struct {
	Body struct {
		Kind    productivity.HierarchyOrderKind `json:"kind" enum:"space,folder,list"`
		Targets []hierarchyOrderTargetInput     `json:"targets" minItems:"1" maxItems:"1000"`
	}
}

type hierarchyOrderTargetBody struct {
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	Order   int    `json:"order"`
}

type spaceCreateInput struct {
	Body struct {
		Name         string                    `json:"name"`
		Description  string                    `json:"description,omitempty"`
		Icon         string                    `json:"icon,omitempty"`
		Color        string                    `json:"color,omitempty"`
		Order        int                       `json:"order,omitempty"`
		ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty"`
		Slug         string                    `json:"slug,omitempty"`
	}
}

type spaceUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name         string                    `json:"name"`
		Description  string                    `json:"description"`
		Icon         string                    `json:"icon"`
		Color        string                    `json:"color"`
		Order        int                       `json:"order"`
		ItemOpenMode productivity.ItemOpenMode `json:"itemOpenMode,omitempty"`
		Slug         *string                   `json:"slug,omitempty" doc:"Absent pour conserver l'adresse ; vide pour revenir à l'identifiant."`
		Version      uint64                    `json:"version" minimum:"1"`
	}
}

type folderCreateInput struct {
	Body struct {
		SpaceID string `json:"spaceId"`
		Name    string `json:"name"`
		Icon    string `json:"icon,omitempty"`
		Color   string `json:"color,omitempty"`
		Order   int    `json:"order,omitempty"`
		Slug    string `json:"slug,omitempty"`
	}
}

type folderUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name    string  `json:"name"`
		Icon    string  `json:"icon"`
		Color   string  `json:"color"`
		Order   int     `json:"order"`
		Slug    *string `json:"slug,omitempty" doc:"Absent pour conserver l'adresse ; vide pour revenir à l'identifiant."`
		Version uint64  `json:"version" minimum:"1"`
	}
}

type folderMoveInput struct {
	ID   string `path:"id"`
	Body struct {
		SpaceID string `json:"spaceId"`
		Order   int    `json:"order"`
		Version uint64 `json:"version" minimum:"1"`
	}
}

type listMoveInput struct {
	ID   string `path:"id"`
	Body struct {
		SpaceID  string `json:"spaceId,omitempty"`
		FolderID string `json:"folderId,omitempty"`
		Order    int    `json:"order"`
		Version  uint64 `json:"version" minimum:"1"`
	}
}

func spaceBodyOf(v productivity.Space) spaceBody {
	return spaceBody{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, Description: v.Description, Icon: v.Icon,
		Color: v.Color, Order: v.Order, ItemOpenMode: productivity.NormalizeItemOpenMode(v.ItemOpenMode),
		Slug: v.Slug, Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: &v.CreatedAt, UpdatedAt: &v.UpdatedAt,
	}
}

func folderBodyOf(v productivity.Folder) folderBody {
	return folderBody{
		ID: v.ID, OwnerID: v.OwnerID, SpaceID: v.SpaceID, Name: v.Name, Icon: v.Icon, Color: v.Color,
		Order: v.Order, Slug: v.Slug, Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: &v.CreatedAt, UpdatedAt: &v.UpdatedAt,
	}
}

func (h *Handler) listSpaces(ctx context.Context, in *hierarchyQuery) (*organizationListOutput[[]spaceBody], error) {
	return listHierarchy(ctx, h, in, h.organization.ListSpaces, scopeCheckSpace,
		func(v productivity.Space) string { return v.ID }, spaceBodyOf)
}

// listHierarchy lists spaces or folders, keeping those the person may see.
func listHierarchy[T, B any](
	ctx context.Context,
	h *Handler,
	in *hierarchyQuery,
	list func(context.Context, string, productivity.OrganizationFilter) ([]T, error),
	visible scopeCheck,
	idOf func(T) string,
	bodyOf func(T) B,
) (*organizationListOutput[[]B], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	archived, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	values, err := list(ctx, owner, productivity.OrganizationFilter{Archived: archived})
	if err != nil {
		return nil, problem(err)
	}

	scope, err := h.accessScope(ctx)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]B, 0, len(values))

	for _, value := range values {
		if visible(scope, idOf(value)) {
			out = append(out, bodyOf(value))
		}
	}

	return &organizationListOutput[[]B]{out}, nil
}

func (h *Handler) createSpace(ctx context.Context, in *spaceCreateInput) (*organizationListOutput[spaceBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.organization.CreateSpace(ctx, owner, productivity.Space{
		Name: b.Name, Description: b.Description, Icon: b.Icon, Color: b.Color, Order: b.Order,
		ItemOpenMode: b.ItemOpenMode, Slug: b.Slug,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[spaceBody]{spaceBodyOf(v)}, nil
}

func (h *Handler) getSpace(ctx context.Context, in *idInput) (*organizationListOutput[spaceBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.GetSpace(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	if err = h.requireVisible(ctx, scopeCheckSpace, v.ID); err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[spaceBody]{spaceBodyOf(v)}, nil
}

func (h *Handler) updateSpace(ctx context.Context, in *spaceUpdateInput) (*organizationListOutput[spaceBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	update := productivity.Space{
		ID: in.ID, OwnerID: owner, Name: b.Name, Description: b.Description, Icon: b.Icon,
		Color: b.Color, Order: b.Order, ItemOpenMode: b.ItemOpenMode, Version: b.Version,
	}
	if b.Slug != nil {
		update.Slug, update.SlugSet = *b.Slug, true
	}

	v, err := h.organization.UpdateSpace(ctx, update)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[spaceBody]{spaceBodyOf(v)}, nil
}

func (h *Handler) archiveSpace(ctx context.Context, in *versionInput) (*organizationListOutput[spaceBody], error) {
	return h.setSpaceArchived(ctx, in, false)
}

func (h *Handler) restoreSpace(ctx context.Context, in *versionInput) (*organizationListOutput[spaceBody], error) {
	return h.setSpaceArchived(ctx, in, true)
}

func (h *Handler) setSpaceArchived(
	ctx context.Context,
	in *versionInput,
	restore bool,
) (*organizationListOutput[spaceBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.ArchiveSpace(ctx, owner, in.ID, in.Body.Version, restore)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[spaceBody]{spaceBodyOf(v)}, nil
}

func (h *Handler) listFolders(
	ctx context.Context,
	in *hierarchyQuery,
) (*organizationListOutput[[]folderBody], error) {
	return listHierarchy(ctx, h, in, h.organization.ListFolders, scopeCheckFolder,
		func(v productivity.Folder) string { return v.ID }, folderBodyOf)
}

func (h *Handler) createFolder(
	ctx context.Context,
	in *folderCreateInput,
) (*organizationListOutput[folderBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.organization.CreateFolder(ctx, owner, productivity.Folder{
		SpaceID: b.SpaceID, Name: b.Name, Icon: b.Icon, Color: b.Color, Order: b.Order, Slug: b.Slug,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[folderBody]{folderBodyOf(v)}, nil
}

func (h *Handler) getFolder(ctx context.Context, in *idInput) (*organizationListOutput[folderBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.GetFolder(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	if err = h.requireVisible(ctx, scopeCheckFolder, v.ID); err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[folderBody]{folderBodyOf(v)}, nil
}

func (h *Handler) updateFolder(
	ctx context.Context,
	in *folderUpdateInput,
) (*organizationListOutput[folderBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	update := productivity.Folder{
		ID: in.ID, OwnerID: owner, Name: b.Name, Icon: b.Icon, Color: b.Color, Order: b.Order, Version: b.Version,
	}
	if b.Slug != nil {
		update.Slug, update.SlugSet = *b.Slug, true
	}

	v, err := h.organization.UpdateFolder(ctx, update)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[folderBody]{folderBodyOf(v)}, nil
}

func (h *Handler) moveFolder(
	ctx context.Context,
	in *folderMoveInput,
) (*organizationListOutput[folderBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.MoveFolder(ctx, owner, in.ID, in.Body.SpaceID, in.Body.Order, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[folderBody]{folderBodyOf(v)}, nil
}

func (h *Handler) archiveFolder(ctx context.Context, in *versionInput) (*organizationListOutput[folderBody], error) {
	return h.setFolderArchived(ctx, in, false)
}

func (h *Handler) restoreFolder(ctx context.Context, in *versionInput) (*organizationListOutput[folderBody], error) {
	return h.setFolderArchived(ctx, in, true)
}

func (h *Handler) setFolderArchived(
	ctx context.Context,
	in *versionInput,
	restore bool,
) (*organizationListOutput[folderBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	v, err := h.organization.ArchiveFolder(ctx, owner, in.ID, in.Body.Version, restore)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[folderBody]{folderBodyOf(v)}, nil
}

func (h *Handler) moveOrganizationList(
	ctx context.Context,
	in *listMoveInput,
) (*organizationListOutput[organizationListBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body

	v, err := h.organization.MoveList(ctx, owner, in.ID, b.Version, b.SpaceID, b.FolderID, b.Order)
	if err != nil {
		return nil, problem(err)
	}

	return &organizationListOutput[organizationListBody]{organizationListBodyOf(v)}, nil
}

func (h *Handler) reorderOrganizationHierarchy(
	ctx context.Context,
	in *hierarchyReorderInput,
) (*organizationListOutput[[]hierarchyOrderTargetBody], error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	targets := make([]productivity.HierarchyOrderTarget, len(in.Body.Targets))
	for index, target := range in.Body.Targets {
		targets[index] = productivity.HierarchyOrderTarget{
			ID: target.ID, Version: target.Version, Order: target.Order,
		}
	}

	values, err := h.organization.ReorderHierarchy(ctx, owner, in.Body.Kind, targets)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]hierarchyOrderTargetBody, len(values))
	for index, value := range values {
		out[index] = hierarchyOrderTargetBody{
			ID: value.ID, Version: value.Version, Order: value.Order,
		}
	}

	return &organizationListOutput[[]hierarchyOrderTargetBody]{out}, nil
}
