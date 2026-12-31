package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerDashboards(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/dashboards", "list-productivity-dashboards", h.listProductivityDashboards)
	reg(api, http.MethodPost, "/api/v1/dashboards", "create-productivity-dashboard", h.createProductivityDashboard)
	reg(api, http.MethodGet, "/api/v1/dashboards/{id}", "get-productivity-dashboard", h.getProductivityDashboard)
	reg(api, http.MethodPut, "/api/v1/dashboards/{id}", "update-productivity-dashboard", h.updateProductivityDashboard)
	reg(
		api,
		http.MethodGet,
		"/api/v1/dashboards/{id}/read-model",
		"get-productivity-dashboard-read-model",
		h.getProductivityDashboardReadModel,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/dashboards/{id}/archive",
		"archive-productivity-dashboard",
		h.archiveProductivityDashboard,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/dashboards/{id}/restore",
		"restore-productivity-dashboard",
		h.restoreProductivityDashboard,
	)
}
