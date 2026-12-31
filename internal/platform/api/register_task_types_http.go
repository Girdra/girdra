package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerTaskTypes(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/task-types", "list-task-types", h.listTaskTypes)
	reg(api, http.MethodPost, "/api/v1/task-types", "create-task-type", h.createTaskType)
	reg(api, http.MethodGet, "/api/v1/task-types/{id}", "get-task-type", h.getTaskType)
	reg(api, http.MethodPut, "/api/v1/task-types/{id}", "update-task-type", h.updateTaskType)
	reg(api, http.MethodPost, "/api/v1/task-types/{id}/duplicate", "duplicate-task-type", h.duplicateTaskType)
	reg(
		api,
		http.MethodPost,
		"/api/v1/task-types/{id}/replace-and-archive",
		"replace-and-archive-task-type",
		h.replaceAndArchiveTaskType,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/task-types/base-task/replace",
		"replace-base-task-type",
		h.replaceBaseTaskType,
	)
	reg(api, http.MethodPost, "/api/v1/task-types/{id}/archive", "archive-task-type", h.archiveTaskType)
	reg(api, http.MethodPost, "/api/v1/task-types/{id}/restore", "restore-task-type", h.restoreTaskType)
}
