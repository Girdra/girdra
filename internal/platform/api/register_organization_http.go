package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerOrganization(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/lists", "list-organization-lists", h.listOrganizationLists)
	registerItemPrefixes(api, h)
	reg(api, http.MethodPost, "/api/v1/lists", "create-organization-list", h.createOrganizationList)
	reg(api, http.MethodPut, "/api/v1/lists/{id}", "update-organization-list", h.updateOrganizationList)
	reg(api, http.MethodPost, "/api/v1/lists/{id}/archive", "archive-organization-list", h.archiveOrganizationList)
	reg(api, http.MethodPost, "/api/v1/lists/{id}/restore", "restore-organization-list", h.restoreOrganizationList)
	reg(api, http.MethodPost, "/api/v1/lists/{id}/move", "move-organization-list", h.moveOrganizationList)
	reg(
		api,
		http.MethodPost,
		"/api/v1/hierarchy/reorder",
		"reorder-organization-hierarchy",
		h.reorderOrganizationHierarchy,
	)
	reg(api, http.MethodGet, "/api/v1/spaces", "list-organization-spaces", h.listSpaces)
	reg(api, http.MethodPost, "/api/v1/spaces", "create-organization-space", h.createSpace)
	reg(api, http.MethodGet, "/api/v1/spaces/{id}", "get-organization-space", h.getSpace)
	reg(api, http.MethodPut, "/api/v1/spaces/{id}", "update-organization-space", h.updateSpace)
	reg(api, http.MethodPost, "/api/v1/spaces/{id}/archive", "archive-organization-space", h.archiveSpace)
	reg(api, http.MethodPost, "/api/v1/spaces/{id}/restore", "restore-organization-space", h.restoreSpace)
	reg(api, http.MethodGet, "/api/v1/folders", "list-organization-folders", h.listFolders)
	reg(api, http.MethodPost, "/api/v1/folders", "create-organization-folder", h.createFolder)
	reg(api, http.MethodGet, "/api/v1/folders/{id}", "get-organization-folder", h.getFolder)
	reg(api, http.MethodPut, "/api/v1/folders/{id}", "update-organization-folder", h.updateFolder)
	reg(api, http.MethodPost, "/api/v1/folders/{id}/move", "move-organization-folder", h.moveFolder)
	reg(api, http.MethodPost, "/api/v1/folders/{id}/archive", "archive-organization-folder", h.archiveFolder)
	reg(api, http.MethodPost, "/api/v1/folders/{id}/restore", "restore-organization-folder", h.restoreFolder)
	reg(api, http.MethodPost, "/api/v1/items", "create-organization-item", h.createOrganizationItem)
	reg(
		api,
		http.MethodPost,
		"/api/v1/items/bulk-update",
		"bulk-update-organization-items",
		h.bulkUpdateOrganizationItems,
	)
	reg(api, http.MethodGet, "/api/v1/items", "list-organization-items", h.listOrganizationItems)
	reg(api, http.MethodGet, "/api/v1/search", "global-search", h.globalSearchItems)
	reg(api, http.MethodPost, "/api/v1/items/view-totals", "organization-view-totals", h.organizationViewTotals)
	reg(api, http.MethodGet, "/api/v1/items/{id}/comments", "list-item-comments", h.listItemComments)
	reg(api, http.MethodGet, "/api/v1/item-link-badges", "list-item-link-badges", h.listItemLinkBadges)
	reg(api, http.MethodGet, "/api/v1/items/{id}/links", "list-item-links", h.listItemLinks)
	reg(api, http.MethodGet, "/api/v1/items/{id}/links/history", "list-item-link-history", h.listItemLinkHistory)
	reg(api, http.MethodPost, "/api/v1/items/{id}/links", "create-item-link", h.createItemLink)
	reg(api, http.MethodPut, "/api/v1/items/{id}/links/{linkId}", "update-item-link", h.updateItemLink)
	reg(api, http.MethodPost, "/api/v1/items/{id}/links/{linkId}/archive", "archive-item-link", h.archiveItemLink)
	reg(api, http.MethodPost, "/api/v1/items/{id}/comments", "create-item-comment", h.createItemComment)
	reg(api, http.MethodPut, "/api/v1/items/{id}/comments/{commentId}", "update-item-comment", h.updateItemComment)
	reg(
		api,
		http.MethodPost,
		"/api/v1/items/{id}/comments/{commentId}/archive",
		"archive-item-comment",
		h.archiveItemComment,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/items/{id}/comments/{commentId}/restore",
		"restore-item-comment",
		h.restoreItemComment,
	)
	reg(api, http.MethodGet, "/api/v1/items/{id}", "get-organization-item", h.getOrganizationItem)
	registerItemPullRequests(api, h)
	reg(api, http.MethodPut, "/api/v1/items/{id}", "update-organization-item", h.updateOrganizationItem)
	reg(api, http.MethodPut, "/api/v1/items/{id}/parent", "set-organization-item-parent", h.setOrganizationItemParent)
	reg(api, http.MethodPost, "/api/v1/items/{id}/complete", "complete-organization-item", h.completeOrganizationItem)
	reg(api, http.MethodPost, "/api/v1/items/{id}/archive", "archive-organization-item", h.archiveOrganizationItem)
	reg(api, http.MethodPost, "/api/v1/items/{id}/restore", "restore-organization-item", h.restoreOrganizationItem)
	reg(api, http.MethodGet, "/api/v1/fields", "list-organization-fields", h.listOrganizationFields)
	reg(api, http.MethodGet, "/api/v1/relation-choices", "list-relation-choices", h.listRelationChoices)
	reg(api, http.MethodPost, "/api/v1/fields", "create-organization-field", h.createOrganizationField)
	reg(api, http.MethodGet, "/api/v1/fields/{id}", "get-organization-field", h.getOrganizationField)
	reg(api, http.MethodPut, "/api/v1/fields/{id}", "update-organization-field", h.updateOrganizationField)
	reg(api, http.MethodPost, "/api/v1/fields/{id}/archive", "archive-organization-field", h.archiveOrganizationField)
	reg(api, http.MethodPost, "/api/v1/fields/{id}/restore", "restore-organization-field", h.restoreOrganizationField)
}
