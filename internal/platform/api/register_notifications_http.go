package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerNotifications(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/notifications",
		"list-notifications",
		h.listNotifications,
	)
	reg(api, http.MethodGet, "/api/v1/inbox/preferences", "get-inbox-preferences", h.getInboxPreferences)
	reg(api, http.MethodPut, "/api/v1/inbox/preferences", "update-inbox-preferences", h.updateInboxPreferences)
	reg(api, http.MethodGet, "/api/v1/apps/preferences", "get-app-preferences", h.getAppPreferences)
	reg(api, http.MethodPut, "/api/v1/apps/preferences", "update-app-preferences", h.updateAppPreferences)
	reg(api, http.MethodGet, "/api/v1/apps/calendar", "get-calendar-feed", h.getCalendarFeed)
	reg(api, http.MethodPut, "/api/v1/apps/calendar", "update-calendar-feed", h.updateCalendarFeed)
	reg(api, http.MethodPost, "/api/v1/apps/calendar/token", "rotate-calendar-token", h.rotateCalendarToken)
	reg(api, http.MethodPost, "/api/v1/apps/calendar/token/revoke", "revoke-calendar-token", h.revokeCalendarToken)
	reg(
		api,
		http.MethodGet,
		"/api/v1/notification-subscriptions/config",
		"get-web-push-configuration",
		h.getWebPushConfiguration,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/notification-subscriptions",
		"list-notification-subscriptions",
		h.listNotificationSubscriptions,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notification-subscriptions",
		"create-notification-subscription",
		h.createNotificationSubscription,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notification-subscriptions/{id}/revoke",
		"revoke-notification-subscription",
		h.revokeNotificationSubscription,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notifications/{id}/read",
		"mark-notification-read",
		h.markNotificationRead,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notifications/test",
		"test-notification",
		h.testNotification,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notifications/read-all",
		"mark-all-notifications-read",
		h.markAllNotificationsRead,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/notifications/{id}/archive",
		"archive-notification",
		h.archiveNotification,
	)
	reg(api, http.MethodPost, "/api/v1/notifications/{id}/restore", "restore-notification", h.restoreNotification)
	reg(api, http.MethodPost, "/api/v1/notifications/{id}/snooze", "snooze-notification", h.snoozeNotification)
	reg(api, http.MethodPost, "/api/v1/notifications/{id}/unread", "mark-notification-unread", h.markNotificationUnread)
}
