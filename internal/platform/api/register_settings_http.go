package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerSettings(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/settings/runtime",
		"get-runtime-settings",
		h.getRuntimeSettings,
	)
	reg(
		api,
		http.MethodPut,
		"/api/v1/settings/runtime",
		"update-runtime-settings",
		h.updateRuntimeSettings,
	)
}
