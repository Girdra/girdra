package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerFollowUpLists(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/follow-up-lists", "list-follow-up-lists", h.listFollowUpLists)
	reg(api, http.MethodPost, "/api/v1/follow-up-lists", "create-follow-up-list", h.createFollowUpList)
	reg(api, http.MethodGet, "/api/v1/follow-up-lists/{id}", "get-follow-up-list", h.getFollowUpList)
	reg(api, http.MethodPut, "/api/v1/follow-up-lists/{id}", "update-follow-up-list", h.updateFollowUpList)
	reg(api, http.MethodPost, "/api/v1/follow-up-lists/{id}/archive", "archive-follow-up-list", h.archiveFollowUpList)
	reg(api, http.MethodPost, "/api/v1/follow-up-lists/{id}/restore", "restore-follow-up-list", h.restoreFollowUpList)
}
