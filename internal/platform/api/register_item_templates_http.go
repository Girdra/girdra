package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerItemTemplates(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/item-templates", "list-item-templates", h.listItemTemplates)
	reg(api, http.MethodPost, "/api/v1/item-templates", "create-item-template", h.createItemTemplate)
	reg(api, http.MethodGet, "/api/v1/item-templates/{id}", "get-item-template", h.getItemTemplate)
	reg(api, http.MethodPut, "/api/v1/item-templates/{id}", "update-item-template", h.updateItemTemplate)
	reg(
		api,
		http.MethodPost,
		"/api/v1/item-templates/{id}/duplicate",
		"duplicate-item-template",
		h.duplicateItemTemplate,
	)
	reg(api, http.MethodPost, "/api/v1/item-templates/{id}/archive", "archive-item-template", h.archiveItemTemplate)
	reg(api, http.MethodPost, "/api/v1/item-templates/{id}/restore", "restore-item-template", h.restoreItemTemplate)
}
