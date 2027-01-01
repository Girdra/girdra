package api

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

type savedViewBody struct {
	ID            string                          `json:"id"`
	OwnerID       string                          `json:"ownerId"`
	Name          string                          `json:"name"`
	Domain        string                          `json:"domain"`
	Filters       map[string]string               `json:"filters,omitempty"`
	Sort          string                          `json:"sort"`
	GroupBy       string                          `json:"groupBy"`
	Density       string                          `json:"density"`
	Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
	Location      *productivity.ViewLocation      `json:"location,omitempty"`
	Pinned        bool                            `json:"pinned"`
	Protected     bool                            `json:"protected"`
	Default       bool                            `json:"default"`
	Icon          string                          `json:"icon,omitempty"`
	Order         int                             `json:"order"`
	Version       uint64                          `json:"version"`
	ArchivedAt    *time.Time                      `json:"archivedAt,omitempty"`
	CreatedAt     time.Time                       `json:"createdAt"`
	UpdatedAt     time.Time                       `json:"updatedAt"`
}
type followUpListBody struct {
	ID          string                     `json:"id"`
	OwnerID     string                     `json:"ownerId"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Domain      string                     `json:"domain"`
	Order       int                        `json:"order"`
	Resources   []productivity.ResourceRef `json:"resources"`
	Version     uint64                     `json:"version"`
	ArchivedAt  *time.Time                 `json:"archivedAt,omitempty"`
	CreatedAt   time.Time                  `json:"createdAt"`
	UpdatedAt   time.Time                  `json:"updatedAt"`
}
type productivityListInput struct {
	Archived string `query:"archived" enum:"true,false"`
	Domain   string `query:"domain"`
}
type savedViewCreateBody struct {
	ID            string                          `json:"id,omitempty"`
	Name          string                          `json:"name"`
	Domain        string                          `json:"domain"`
	Filters       map[string]string               `json:"filters"`
	Sort          string                          `json:"sort"`
	GroupBy       string                          `json:"groupBy"`
	Density       string                          `json:"density"`
	Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
	Location      *productivity.ViewLocation      `json:"location,omitempty"`
	Pinned        bool                            `json:"pinned,omitempty"`
	Protected     bool                            `json:"protected,omitempty"`
	Default       bool                            `json:"default,omitempty"`
	Icon          string                          `json:"icon,omitempty"`
	Order         int                             `json:"order,omitempty"`
}
type savedViewCreateInput struct {
	Body savedViewCreateBody
}
type standardViewsEnsureInput struct {
	Body struct {
		ListID string `json:"listId"`
	}
}
type savedViewUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name          string                          `json:"name"`
		Domain        string                          `json:"domain"`
		Filters       map[string]string               `json:"filters"`
		Sort          string                          `json:"sort"`
		GroupBy       string                          `json:"groupBy"`
		Density       string                          `json:"density"`
		Configuration *productivity.ViewConfiguration `json:"configuration,omitempty"`
		Location      *productivity.ViewLocation      `json:"location,omitempty"`
		Pinned        bool                            `json:"pinned,omitempty"`
		Protected     bool                            `json:"protected,omitempty"`
		Default       bool                            `json:"default,omitempty"`
		Icon          string                          `json:"icon,omitempty"`
		Order         int                             `json:"order,omitempty"`
		Version       uint64                          `json:"version"`
	}
}
type followUpListCreateInput struct {
	Body struct {
		Name, Description, Domain string
		Order                     int
		Resources                 []productivity.ResourceRef
	}
}
type followUpListUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name, Description, Domain string
		Order                     int
		Resources                 []productivity.ResourceRef
		Version                   uint64
	}
}
type productivityOutput[T any] struct{ Body T }

func viewBody(v productivity.SavedView) savedViewBody {
	return savedViewBody{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, Domain: v.Domain,
		Filters: v.Filters, Sort: v.Sort, GroupBy: v.GroupBy, Density: v.Density,
		Configuration: v.Configuration, Location: v.Location, Pinned: v.Pinned, Protected: v.Protected,
		Default: v.Default, Icon: v.Icon, Order: v.Order, Version: v.Version, ArchivedAt: v.ArchivedAt,
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

func listBody(v productivity.FollowUpList) followUpListBody {
	return followUpListBody{
		v.ID,
		v.OwnerID,
		v.Name,
		v.Description,
		v.Domain,
		v.Order,
		v.Resources,
		v.Version,
		v.ArchivedAt,
		v.CreatedAt,
		v.UpdatedAt,
	}
}
func (h *Handler) owner() (string, error) { return h.currentUserID() }

func (h *Handler) listSavedViews(
	ctx context.Context,
	in *productivityListInput,
) (*productivityOutput[[]savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	a, e := optionalBool(in.Archived)
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ListViews(ctx, o, productivity.Filter{Archived: a, Domain: in.Domain})
	if e != nil {
		return nil, problem(e)
	}

	scope, e := h.accessScope(ctx)
	if e != nil {
		return nil, problem(e)
	}

	out := make([]savedViewBody, 0, len(v))

	for _, x := range v {
		// A member sees the views of the lists shared with them, or the views
		// shared one by one, never the view models.
		if !scope.ViewVisible(x) {
			continue
		}

		out = append(out, viewBody(x))
	}

	return &productivityOutput[[]savedViewBody]{out}, nil
}

func (h *Handler) createSavedView(
	ctx context.Context,
	in *savedViewCreateInput,
) (*productivityOutput[savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	b := in.Body

	v, e := h.productivity.CreateSavedView(ctx, savedViewFromCreateInput(o, b))
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[savedViewBody]{viewBody(v)}, nil
}

func savedViewFromCreateInput(owner string, body savedViewCreateBody) productivity.SavedView {
	return productivity.SavedView{
		ID:            body.ID,
		OwnerID:       owner,
		Name:          body.Name,
		Domain:        body.Domain,
		Filters:       body.Filters,
		Sort:          body.Sort,
		GroupBy:       body.GroupBy,
		Density:       body.Density,
		Configuration: body.Configuration,
		Location:      body.Location,
		Pinned:        body.Pinned,
		Protected:     body.Protected,
		Default:       body.Default,
		Icon:          body.Icon,
		Order:         body.Order,
	}
}

func (h *Handler) ensureStandardViews(
	ctx context.Context,
	in *standardViewsEnsureInput,
) (*productivityOutput[[]savedViewBody], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	views, err := h.productivity.EnsureStandardViews(ctx, owner, in.Body.ListID)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]savedViewBody, len(views))
	for i, view := range views {
		out[i] = viewBody(view)
	}

	return &productivityOutput[[]savedViewBody]{out}, nil
}

func (h *Handler) getSavedView(ctx context.Context, in *idInput) (*productivityOutput[savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.GetView(ctx, o, in.ID)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[savedViewBody]{viewBody(v)}, nil
}

//nolint:dupl // Transport handlers map different versioned productivity resources.
func (h *Handler) updateSavedView(
	ctx context.Context,
	in *savedViewUpdateInput,
) (*productivityOutput[savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	b := in.Body

	v, e := h.productivity.UpdateView(
		ctx,
		productivity.SavedView{
			ID:            in.ID,
			OwnerID:       o,
			Name:          b.Name,
			Domain:        b.Domain,
			Filters:       b.Filters,
			Sort:          b.Sort,
			GroupBy:       b.GroupBy,
			Density:       b.Density,
			Configuration: b.Configuration,
			Location:      b.Location,
			Pinned:        b.Pinned,
			Protected:     b.Protected,
			Default:       b.Default,
			Icon:          b.Icon,
			Order:         b.Order,
			Version:       b.Version,
		},
	)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[savedViewBody]{viewBody(v)}, nil
}

func (h *Handler) archiveSavedView(ctx context.Context, in *versionInput) (*productivityOutput[savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ArchiveView(ctx, o, in.ID, in.Body.Version, false)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[savedViewBody]{viewBody(v)}, nil
}

func (h *Handler) restoreSavedView(ctx context.Context, in *versionInput) (*productivityOutput[savedViewBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ArchiveView(ctx, o, in.ID, in.Body.Version, true)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[savedViewBody]{viewBody(v)}, nil
}

func (h *Handler) listFollowUpLists(
	ctx context.Context,
	in *productivityListInput,
) (*productivityOutput[[]followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	a, e := optionalBool(in.Archived)
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ListLists(ctx, o, productivity.Filter{Archived: a})
	if e != nil {
		return nil, problem(e)
	}

	out := make([]followUpListBody, len(v))
	for i, x := range v {
		out[i] = listBody(x)
	}

	return &productivityOutput[[]followUpListBody]{out}, nil
}

func (h *Handler) createFollowUpList(
	ctx context.Context,
	in *followUpListCreateInput,
) (*productivityOutput[followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	b := in.Body

	v, e := h.productivity.CreateList(ctx, o, b.Name, b.Description, b.Domain, b.Order, b.Resources)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[followUpListBody]{listBody(v)}, nil
}

func (h *Handler) getFollowUpList(ctx context.Context, in *idInput) (*productivityOutput[followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.GetList(ctx, o, in.ID)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[followUpListBody]{listBody(v)}, nil
}

func (h *Handler) updateFollowUpList(
	ctx context.Context,
	in *followUpListUpdateInput,
) (*productivityOutput[followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	b := in.Body

	v, e := h.productivity.UpdateList(
		ctx,
		productivity.FollowUpList{
			ID:          in.ID,
			OwnerID:     o,
			Name:        b.Name,
			Description: b.Description,
			Domain:      b.Domain,
			Order:       b.Order,
			Resources:   b.Resources,
			Version:     b.Version,
		},
	)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[followUpListBody]{listBody(v)}, nil
}

func (h *Handler) archiveFollowUpList(
	ctx context.Context,
	in *versionInput,
) (*productivityOutput[followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ArchiveList(ctx, o, in.ID, in.Body.Version, false)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[followUpListBody]{listBody(v)}, nil
}

func (h *Handler) restoreFollowUpList(
	ctx context.Context,
	in *versionInput,
) (*productivityOutput[followUpListBody], error) {
	o, e := h.owner()
	if e != nil {
		return nil, problem(e)
	}

	v, e := h.productivity.ArchiveList(ctx, o, in.ID, in.Body.Version, true)
	if e != nil {
		return nil, problem(e)
	}

	return &productivityOutput[followUpListBody]{listBody(v)}, nil
}
