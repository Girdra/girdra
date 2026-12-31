package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerProductivityInstall(api huma.API) {
	reg(
		api,
		http.MethodPost,
		"/api/v1/productivity/install",
		"install-productivity-defaults",
		h.installProductivityDefaults,
	)
	reg(api, http.MethodGet, "/api/v1/sample-data", "get-sample-data", h.getSampleData)
	reg(api, http.MethodDelete, "/api/v1/sample-data", "remove-sample-data", h.removeSampleData)
}
