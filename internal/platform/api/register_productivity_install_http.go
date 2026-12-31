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
}
