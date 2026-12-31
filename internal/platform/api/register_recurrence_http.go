package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerRecurrence(api huma.API) {
	reg(api, http.MethodPost, "/api/v1/recurrence-rules", "create-recurrence-rule", h.createRecurrenceRule)
	reg(api, http.MethodPut, "/api/v1/recurrence-rules/{id}", "update-recurrence-rule", h.updateRecurrenceRule)
	reg(api, http.MethodGet, "/api/v1/recurrence-rules", "list-recurrence-rules", h.listRecurrenceRules)
	reg(api, http.MethodPost, "/api/v1/recurrence-rules/preview", "preview-recurrence-rule", h.previewRecurrence)
	reg(api, http.MethodGet, "/api/v1/recurrence-rules/{id}", "get-recurrence-rule", h.getRecurrenceRule)
	reg(api, http.MethodPost, "/api/v1/recurrence-rules/{id}/pause", "pause-recurrence-rule", h.pauseRecurrenceRule)
	reg(api, http.MethodPost, "/api/v1/recurrence-rules/{id}/resume", "resume-recurrence-rule", h.resumeRecurrenceRule)
	reg(
		api,
		http.MethodPost,
		"/api/v1/recurrence-rules/{id}/archive",
		"archive-recurrence-rule",
		h.archiveRecurrenceRule,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/recurrence-rules/{id}/restore",
		"restore-recurrence-rule",
		h.restoreRecurrenceRule,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/recurrence-rules/{id}/occurrences",
		"generate-recurrence-occurrence",
		h.generateRecurrenceOccurrence,
	)
}
