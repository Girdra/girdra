package api

import (
	"context"

	"go.girdra.dev/girdra/internal/productivity"
)

type dashboardCreateInput struct {
	Body struct {
		Name    string                         `json:"name"`
		ListIDs []string                       `json:"listIds"`
		Widgets []productivity.DashboardWidget `json:"widgets"`
	}
}

type dashboardUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Name    string                         `json:"name"`
		ListIDs []string                       `json:"listIds"`
		Widgets []productivity.DashboardWidget `json:"widgets"`
		Version uint64                         `json:"version" minimum:"1"`
	}
}

func (h *Handler) listProductivityDashboards(
	ctx context.Context,
	_ *struct{},
) (*productivityOutput[[]productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.ListDashboards(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[[]productivity.Dashboard]{result}, nil
}

func (h *Handler) createProductivityDashboard(
	ctx context.Context,
	in *dashboardCreateInput,
) (*productivityOutput[productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.CreateDashboard(ctx, owner, in.Body.Name, in.Body.ListIDs, in.Body.Widgets)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.Dashboard]{result}, nil
}

func (h *Handler) getProductivityDashboard(
	ctx context.Context,
	in *idInput,
) (*productivityOutput[productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.GetProductivityDashboard(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.Dashboard]{result}, nil
}

func (h *Handler) updateProductivityDashboard(
	ctx context.Context,
	in *dashboardUpdateInput,
) (*productivityOutput[productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.UpdateDashboard(ctx, productivity.Dashboard{
		ID: in.ID, OwnerID: owner, Name: in.Body.Name, ListIDs: in.Body.ListIDs,
		Widgets: in.Body.Widgets, Version: in.Body.Version,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.Dashboard]{result}, nil
}

func (h *Handler) getProductivityDashboardReadModel(
	ctx context.Context,
	in *idInput,
) (*productivityOutput[productivity.DashboardReadModel], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.BuildDashboardReadModel(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.DashboardReadModel]{result}, nil
}

func (h *Handler) archiveProductivityDashboard(
	ctx context.Context,
	in *versionInput,
) (*productivityOutput[productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.ArchiveDashboard(ctx, owner, in.ID, in.Body.Version, false)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.Dashboard]{result}, nil
}

func (h *Handler) restoreProductivityDashboard(
	ctx context.Context,
	in *versionInput,
) (*productivityOutput[productivity.Dashboard], error) {
	owner, err := h.owner()
	if err != nil {
		return nil, problem(err)
	}

	result, err := h.productivity.ArchiveDashboard(ctx, owner, in.ID, in.Body.Version, true)
	if err != nil {
		return nil, problem(err)
	}

	return &productivityOutput[productivity.Dashboard]{result}, nil
}
