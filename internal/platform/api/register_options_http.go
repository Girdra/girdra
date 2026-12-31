package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerOptions(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/options", "list-options", h.listOptions)
	reg(
		api,
		http.MethodPost,
		"/api/v1/options",
		"create-option",
		h.createOption,
	)
	reg(api, http.MethodGet, "/api/v1/options/{id}", "get-option", h.getOption)
	reg(
		api,
		http.MethodPut,
		"/api/v1/options/{id}",
		"update-option",
		h.updateOption,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/options/{id}/archive",
		"archive-option",
		h.archiveOption,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/options/{id}/restore",
		"restore-option",
		h.restoreOption,
	)
}
