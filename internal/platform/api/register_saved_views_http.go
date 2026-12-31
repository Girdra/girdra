package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerSavedViews(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/saved-views", "list-saved-views", h.listSavedViews)
	reg(api, http.MethodPost, "/api/v1/saved-views", "create-saved-view", h.createSavedView)
	reg(
		api,
		http.MethodPost,
		"/api/v1/saved-views/ensure-standard",
		"ensure-standard-saved-views",
		h.ensureStandardViews,
	)
	reg(api, http.MethodGet, "/api/v1/saved-views/{id}", "get-saved-view", h.getSavedView)
	reg(api, http.MethodPut, "/api/v1/saved-views/{id}", "update-saved-view", h.updateSavedView)
	reg(api, http.MethodPost, "/api/v1/saved-views/{id}/archive", "archive-saved-view", h.archiveSavedView)
	reg(api, http.MethodPost, "/api/v1/saved-views/{id}/restore", "restore-saved-view", h.restoreSavedView)
}
