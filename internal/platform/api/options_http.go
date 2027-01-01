package api

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/option"
)

type optionBody struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Label      string     `json:"label"`
	Order      int        `json:"order"`
	Active     bool       `json:"active"`
	Version    uint64     `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}
type (
	optionOutput      struct{ Body optionBody }
	optionsOutput     struct{ Body []optionBody }
	optionCreateInput struct {
		Body struct {
			Type  string `json:"type" minLength:"1"`
			Label string `json:"label" minLength:"1"`
			Order int    `json:"order" minimum:"0"`
		}
	}
)

type optionUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Type    string `json:"type" minLength:"1"`
		Label   string `json:"label" minLength:"1"`
		Order   int    `json:"order" minimum:"0"`
		Version uint64 `json:"version" minimum:"1"`
	}
}
type optionListInput struct {
	Type   string `query:"type"`
	Active string `query:"active" enum:"true,false"`
}

func optionView(v option.Option) optionBody {
	return optionBody{
		v.ID,
		v.Type,
		v.Label,
		v.Order,
		v.Active,
		v.Version,
		v.ArchivedAt,
		v.CreatedAt,
		v.UpdatedAt,
	}
}

func (h *Handler) createOption(
	ctx context.Context,
	in *optionCreateInput,
) (*optionOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	v, e := h.options.Create(ctx, in.Body.Type, in.Body.Label, in.Body.Order)
	if e != nil {
		return nil, problem(e)
	}

	return &optionOutput{optionView(v)}, nil
}

func (h *Handler) getOption(
	ctx context.Context,
	in *idInput,
) (*optionOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	v, e := h.options.Get(ctx, in.ID)
	if e != nil {
		return nil, problem(e)
	}

	return &optionOutput{optionView(v)}, nil
}

func (h *Handler) listOptions(
	ctx context.Context,
	in *optionListInput,
) (*optionsOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	active, e := optionalBool(in.Active)
	if e != nil {
		return nil, problem(e)
	}

	values, e := h.options.List(
		ctx,
		option.Filter{Type: in.Type, Active: active},
	)
	if e != nil {
		return nil, problem(e)
	}

	out := make([]optionBody, len(values))
	for i, v := range values {
		out[i] = optionView(v)
	}

	return &optionsOutput{out}, nil
}

func (h *Handler) updateOption(
	ctx context.Context,
	in *optionUpdateInput,
) (*optionOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	v, e := h.options.Update(
		ctx,
		option.Option{
			ID:      in.ID,
			Type:    in.Body.Type,
			Label:   in.Body.Label,
			Order:   in.Body.Order,
			Version: in.Body.Version,
		},
	)
	if e != nil {
		return nil, problem(e)
	}

	return &optionOutput{optionView(v)}, nil
}

func (h *Handler) archiveOption(
	ctx context.Context,
	in *versionInput,
) (*optionOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	v, e := h.options.Archive(ctx, in.ID, in.Body.Version)
	if e != nil {
		return nil, problem(e)
	}

	return &optionOutput{optionView(v)}, nil
}

func (h *Handler) restoreOption(
	ctx context.Context,
	in *versionInput,
) (*optionOutput, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, problem(e)
	}

	ctx = domain.WithOwner(ctx, owner)

	v, e := h.options.Restore(ctx, in.ID, in.Body.Version)
	if e != nil {
		return nil, problem(e)
	}

	return &optionOutput{optionView(v)}, nil
}
