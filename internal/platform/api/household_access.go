package api

import (
	"context"
	"net/http"
	"strings"

	"girdra.dev/girdra/internal/actor"
	"github.com/gin-gonic/gin"
)

// memberRoute is an API route opened to members who are not administrators.
// Every other route is refused to them: a new route stays closed to members
// until it is added here together with the filtering it needs.
type memberRoute struct {
	method string
	// path is exact, or a prefix when it ends with "/". A "*" segment
	// matches any single segment (an identifier).
	path string
}

// memberRoutes serve what belongs to the connected person (their
// preferences, notifications and push subscriptions), what every member of
// the household may see (the members themselves, for avatars), and the
// hierarchy and items, which their handlers filter to what is shared with
// the person (see internal/access).
var memberRoutes = []memberRoute{
	{http.MethodGet, "/api/v1/spaces"},
	{http.MethodGet, "/api/v1/spaces/*"},
	{http.MethodGet, "/api/v1/folders"},
	{http.MethodGet, "/api/v1/folders/*"},
	{http.MethodGet, "/api/v1/lists"},
	{http.MethodGet, "/api/v1/fields"},
	{http.MethodGet, "/api/v1/saved-views"},
	{http.MethodGet, "/api/v1/task-types"},
	{http.MethodGet, "/api/v1/search"},
	{http.MethodGet, "/api/v1/items"},
	{http.MethodPost, "/api/v1/items"},
	{http.MethodGet, "/api/v1/items/*"},
	{http.MethodPut, "/api/v1/items/*"},
	{http.MethodGet, "/api/v1/items/by-public-id/*"},
	{http.MethodPost, "/api/v1/items/*/complete"},
	{http.MethodPost, "/api/v1/items/*/archive"},
	{http.MethodPost, "/api/v1/items/*/restore"},
	{http.MethodGet, "/api/v1/items/*/comments"},
	{http.MethodPost, "/api/v1/items/*/comments"},
	{http.MethodGet, "/api/v1/items/*/assignees"},
	{http.MethodGet, "/api/v1/household/members"},
	{http.MethodGet, "/api/v1/apps/preferences"},
	{http.MethodPut, "/api/v1/apps/preferences"},
	{http.MethodGet, "/api/v1/inbox/preferences"},
	{http.MethodPut, "/api/v1/inbox/preferences"},
	{http.MethodGet, "/api/v1/notifications"},
	{http.MethodPost, "/api/v1/notifications/"},
	{http.MethodGet, "/api/v1/notification-subscriptions/config"},
	{http.MethodGet, "/api/v1/notification-subscriptions"},
	{http.MethodPost, "/api/v1/notification-subscriptions"},
	{http.MethodPost, "/api/v1/notification-subscriptions/"},
}

// ownerOnlyPrefixes stay reserved to the owner, even for administrators:
// the runtime settings hold the OAuth, session and SMTP secrets.
var ownerOnlyPrefixes = []string{"/api/v1/settings"}

func memberRouteAllowed(method, path string) bool {
	for _, route := range memberRoutes {
		if route.method != method {
			continue
		}

		if route.path == path || (strings.HasSuffix(route.path, "/") && strings.HasPrefix(path, route.path)) ||
			matchSegments(route.path, path) {
			return true
		}
	}

	return false
}

// matchSegments matches a path against a pattern whose "*" segments stand
// for one identifier each.
func matchSegments(pattern, path string) bool {
	if !strings.Contains(pattern, "*") {
		return false
	}

	expected, actual := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(expected) != len(actual) {
		return false
	}

	for index, segment := range expected {
		if (segment == "*" && actual[index] == "") || (segment != "*" && segment != actual[index]) {
			return false
		}
	}

	return true
}

// actorMayUse decides whether the connected person may call an API route.
func actorMayUse(person actor.Actor, method, path string) bool {
	switch person.Role {
	case actor.RoleOwner:
		return true
	case actor.RoleAdmin:
		for _, prefix := range ownerOnlyPrefixes {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				return false
			}
		}

		return true
	case actor.RoleMember, actor.RoleReader:
		return memberRouteAllowed(method, path)
	default:
		return false
	}
}

// householdAccessGate refuses by default the API routes that a member may
// not use. It runs after authentication, which put the actor in the context.
func householdAccessGate() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/v1/") {
			c.Next()

			return
		}

		person, ok := actor.From(c.Request.Context())
		if !ok || !actorMayUse(person, c.Request.Method, path) {
			c.Header("Cache-Control", cacheControlNoStore)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"title": http.StatusText(http.StatusForbidden), "status": http.StatusForbidden,
				"detail": detailForbidden,
			})

			return
		}

		c.Next()
	}
}

// ownerOnly protects a non-API route (such as the security audit) that only
// the owner may read.
func ownerOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		person, ok := actor.From(c.Request.Context())
		if !ok || person.Role != actor.RoleOwner {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"detail": detailForbidden})

			return
		}

		c.Next()
	}
}

// currentActorID is the address of the connected person. Personal data
// (preferences, notifications, push subscriptions) is stored under it, while
// household data stays under the owner (currentUserID).
func (h *Handler) currentActorID(ctx context.Context) (string, error) {
	if person, ok := actor.From(ctx); ok {
		return person.Email, nil
	}

	return h.currentUserID()
}
