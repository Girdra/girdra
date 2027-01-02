package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/portal"
)

// ConfigurePortal wires the publication settings and the anonymous read side.
func ConfigurePortal(h *Handler, service *portal.Service) { h.portal = service }

// publicationSettings is what the owner sends: the server sets the date.
type publicationSettings struct {
	Kind            string   `json:"kind"                   enum:"space,folder,list"`
	ID              string   `json:"id"                                              maxLength:"100" minLength:"1"`
	Published       bool     `json:"published"`
	StatusIDs       []string `json:"statusIds"                                                                     maxItems:"100"`
	ItemTypes       []string `json:"itemTypes"                                                                     maxItems:"100"`
	ItemPrefixes    []string `json:"itemPrefixes,omitempty"                                                        maxItems:"100"`
	FieldIDs        []string `json:"fieldIds"                                                                      maxItems:"100"`
	ShowDescription bool     `json:"showDescription"`
	ShowClosed      bool     `json:"showClosed"                                                                                   required:"false"`
	AcceptRequests  bool     `json:"acceptRequests"                                                                               required:"false"`
	AcceptComments  bool     `json:"acceptComments"                                                                               required:"false"`
	RulesURL        string   `json:"rulesUrl"                                        maxLength:"500"                              required:"false"`
	ViewIDs         []string `json:"viewIds"                                                                       maxItems:"20"  required:"false"`
}

type publicationBody struct {
	Kind            string    `json:"kind"`
	ID              string    `json:"id"`
	Published       bool      `json:"published"`
	StatusIDs       []string  `json:"statusIds"`
	ItemTypes       []string  `json:"itemTypes"`
	ItemPrefixes    []string  `json:"itemPrefixes"`
	FieldIDs        []string  `json:"fieldIds"`
	ShowDescription bool      `json:"showDescription"`
	ShowClosed      bool      `json:"showClosed"`
	AcceptRequests  bool      `json:"acceptRequests"`
	AcceptComments  bool      `json:"acceptComments"`
	RulesURL        string    `json:"rulesUrl,omitempty"`
	ViewIDs         []string  `json:"viewIds"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type (
	publicationListOutput struct{ Body []publicationBody }
	publicationInput      struct{ Body publicationSettings }
	publicationOutput     struct{ Body publicationBody }
	publicationKeyInput   struct {
		Kind string `path:"kind" enum:"space,folder,list"`
		ID   string `path:"id"`
	}
)

func publicationResponse(value portal.Publication) publicationBody {
	return publicationBody{
		Kind:         string(value.Kind),
		ID:           value.ID,
		Published:    value.Published,
		StatusIDs:    nonNilStrings(value.StatusIDs),
		ItemTypes:    nonNilStrings(value.ItemTypes),
		ItemPrefixes: nonNilStrings(value.ItemPrefixes),
		FieldIDs: nonNilStrings(
			value.FieldIDs,
		),
		ShowDescription: value.ShowDescription,
		ShowClosed:      value.ShowClosed,
		AcceptRequests:  value.AcceptRequests,
		AcceptComments:  value.AcceptComments,
		RulesURL:        value.RulesURL,
		ViewIDs:         nonNilStrings(value.ViewIDs),
		UpdatedAt:       value.UpdatedAt,
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}

func (h *Handler) registerPortal(api huma.API) {
	// Under /settings, which only the owner reaches.
	reg(api, http.MethodGet, "/api/v1/settings/portal/publications", "list-portal-publications", h.listPublications)
	reg(api, http.MethodPut, "/api/v1/settings/portal/publications", "save-portal-publication", h.savePublication)
	reg(
		api, http.MethodDelete, "/api/v1/settings/portal/publications/{kind}/{id}",
		"delete-portal-publication", h.deletePublication,
	)
	reg(api, http.MethodGet, "/api/v1/settings/portal/hosts", "list-portal-hosts", h.listPortalHosts)
	reg(api, http.MethodPost, "/api/v1/settings/portal/hosts", "add-portal-host", h.addPortalHost)
	reg(api, http.MethodDelete, "/api/v1/settings/portal/hosts/{name}", "delete-portal-host", h.deletePortalHost)
	h.registerPortalVisitorsAdmin(api)
	h.registerPortalRequestsAdmin(api)
	h.registerPortalEngagementAdmin(api)
}

type portalHostBody struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type (
	portalHostListOutput struct{ Body []portalHostBody }
	portalHostOutput     struct{ Body portalHostBody }
	portalHostInput      struct {
		Body struct {
			Name string `json:"name" maxLength:"253" minLength:"1"`
		}
	}
	portalHostNameInput struct {
		Name string `path:"name"`
	}
)

func (h *Handler) listPortalHosts(ctx context.Context, _ *struct{}) (*portalHostListOutput, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	hosts, err := h.portal.Hosts(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]portalHostBody, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, portalHostBody{Name: host.Name, CreatedAt: host.CreatedAt})
	}

	return &portalHostListOutput{Body: out}, nil
}

func (h *Handler) addPortalHost(ctx context.Context, input *portalHostInput) (*portalHostOutput, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	host, err := h.portal.AddHost(ctx, owner, input.Body.Name)
	if err != nil {
		return nil, problem(err)
	}

	return &portalHostOutput{Body: portalHostBody{Name: host.Name, CreatedAt: host.CreatedAt}}, nil
}

func (h *Handler) deletePortalHost(ctx context.Context, input *portalHostNameInput) (*struct{}, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err = h.portal.RemoveHost(ctx, owner, input.Name); err != nil {
		return nil, problem(err)
	}

	return &struct{}{}, nil
}

// portalHostGate makes a registered host serve the portal and nothing else:
// the application, its API, MCP and OAuth answer a neutral 404 there, so that
// no session of the main application is usable from a portal origin.
func (h *Handler) portalHostGate() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.portal == nil || !h.portal.IsPortalHost(c.Request.Context(), c.Request.Host) {
			c.Next()

			return
		}

		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/public/v1/") || path == "/health" || path == "/ready" {
			c.Next()

			return
		}

		c.Header("Cache-Control", cacheControlNoStore)
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)
	}
}

func (h *Handler) listPublications(ctx context.Context, _ *struct{}) (*publicationListOutput, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.portal.List(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]publicationBody, 0, len(values))
	for _, value := range values {
		out = append(out, publicationResponse(value))
	}

	return &publicationListOutput{Body: out}, nil
}

func (h *Handler) savePublication(ctx context.Context, input *publicationInput) (*publicationOutput, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	body := input.Body

	saved, err := h.portal.Save(ctx, owner, portal.Publication{
		Kind:            portal.NodeKind(body.Kind),
		ID:              body.ID,
		Published:       body.Published,
		StatusIDs:       body.StatusIDs,
		ItemTypes:       body.ItemTypes,
		ItemPrefixes:    body.ItemPrefixes,
		FieldIDs:        body.FieldIDs,
		ShowDescription: body.ShowDescription,
		ShowClosed:      body.ShowClosed,
		AcceptRequests:  body.AcceptRequests,
		AcceptComments:  body.AcceptComments,
		RulesURL:        body.RulesURL,
		ViewIDs:         body.ViewIDs,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &publicationOutput{Body: publicationResponse(saved)}, nil
}

func (h *Handler) deletePublication(ctx context.Context, input *publicationKeyInput) (*struct{}, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err = h.portal.Remove(ctx, owner, portal.NodeKind(input.Kind), input.ID); err != nil {
		return nil, problem(err)
	}

	return &struct{}{}, nil
}

type publicStatusJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	Group string `json:"group,omitempty"`
}

type publicFieldJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type publicItemJSON struct {
	ID          string            `json:"id"`
	PublicID    string            `json:"publicId"`
	ListID      string            `json:"listId"`
	Type        string            `json:"type"`
	Title       string            `json:"title"`
	Description string            `json:"description,omitempty"`
	Status      publicStatusJSON  `json:"status"`
	Fields      []publicFieldJSON `json:"fields"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	Votes       int               `json:"votes"`
	Voted       bool              `json:"voted"`
}

type publicItemPageJSON struct {
	Items      []publicItemJSON `json:"items"`
	Total      int              `json:"total"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

type publicListJSON struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Description     string             `json:"description,omitempty"`
	Icon            string             `json:"icon,omitempty"`
	Color           string             `json:"color,omitempty"`
	Statuses        []publicStatusJSON `json:"statuses"`
	Types           []string           `json:"types"`
	AcceptsRequests bool               `json:"acceptsRequests"`
	AcceptsComments bool               `json:"acceptsComments"`
	RulesURL        string             `json:"rulesUrl,omitempty"`
	Views           []publicViewJSON   `json:"views"`
}

type publicViewJSON struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Kind             string             `json:"kind"`
	ShowEmptyColumns bool               `json:"showEmptyColumns"`
	Columns          []publicColumnJSON `json:"columns"`
}

type publicColumnJSON struct {
	Field string `json:"field"`
	Label string `json:"label,omitempty"`
}

func publicViewsOf(views []portal.PublicView) []publicViewJSON {
	out := make([]publicViewJSON, 0, len(views))

	for _, view := range views {
		columns := make([]publicColumnJSON, 0, len(view.Columns))
		for _, column := range view.Columns {
			columns = append(columns, publicColumnJSON(column))
		}

		out = append(out, publicViewJSON{
			ID: view.ID, Name: view.Name, Kind: view.Kind, ShowEmptyColumns: view.ShowEmptyColumns, Columns: columns,
		})
	}

	return out
}

func publicStatusOf(status portal.PublicStatus) publicStatusJSON {
	return publicStatusJSON{ID: status.ID, Name: status.Name, Color: status.Color, Group: status.Group}
}

func publicItemOf(item portal.PublicItem) publicItemJSON {
	fields := make([]publicFieldJSON, 0, len(item.Fields))
	for _, field := range item.Fields {
		fields = append(fields, publicFieldJSON(field))
	}

	return publicItemJSON{
		ID: item.ID, PublicID: item.PublicID, ListID: item.ListID, Type: item.Type, Title: item.Title,
		Description: item.Description, Status: publicStatusOf(item.Status), Fields: fields,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, Votes: item.Votes, Voted: item.Voted,
	}
}

// registerPortalPublic serves the portal to anonymous visitors. These routes
// sit outside the session, and only return what a publication setting allows.
func (h *Handler) registerPortalPublic(r *gin.Engine) {
	group := r.Group("/api/public/v1", func(c *gin.Context) {
		c.Header("Cache-Control", cacheControlNoStore)
		c.Next()
	})
	group.GET("/lists", h.publicLists)
	group.GET("/lists/:id/items", h.publicItems)
	group.GET("/items/:id", h.publicItem)
	group.GET("/host", h.publicHost)
	group.GET("/proxy/traefik", h.traefikProvider)
	h.registerPortalVisitors(group)
	h.registerPortalRequests(group)
	h.registerPortalComments(group)
	h.registerPortalEngagement(group)
}

// publicHost tells the frontend whether it is served on a portal host.
func (h *Handler) publicHost(c *gin.Context) {
	isPortal := h.portal != nil && h.portal.IsPortalHost(c.Request.Context(), c.Request.Host)
	c.JSON(http.StatusOK, gin.H{"portal": isPortal})
}

var (
	traefikName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,99}$`)
	// A router name is built from the index, never from a host.
	traefikDefaults = map[string]string{"service": "girdra@file", "entrypoint": "websecure", "resolver": "letsencrypt"}
)

// traefikProvider is the dynamic configuration that Traefik polls with its HTTP
// provider: one router per registered portal host, with a certificate obtained
// for that host only. Traefik cannot issue certificates on demand, so the hosts
// that the API knows are the whole list. The names come from the query, and
// only from a restricted alphabet.
func (h *Handler) traefikProvider(c *gin.Context) {
	if h.portal == nil {
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)

		return
	}

	options := map[string]string{}

	for key, fallback := range traefikDefaults {
		value := c.DefaultQuery(key, fallback)
		if !traefikName.MatchString(value) {
			httpproblem.Abort(c, http.StatusBadRequest, message.NotFound)

			return
		}

		options[key] = value
	}

	names, err := h.portal.HostNames(c.Request.Context())
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	routers := make(map[string]any, len(names))

	for i, name := range names {
		routers["girdra-portal-"+strconv.Itoa(i)] = gin.H{
			"rule":        "Host(`" + name + "`)",
			"entryPoints": []string{options["entrypoint"]},
			"service":     options["service"],
			"tls":         gin.H{"certResolver": options["resolver"]},
		}
	}

	c.JSON(http.StatusOK, gin.H{schemeHTTP: gin.H{"routers": routers}})
}

func (h *Handler) publicOwner(c *gin.Context) (string, bool) {
	if h.portal == nil {
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)

		return "", false
	}

	owner, err := h.currentUserID()
	if err != nil {
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)

		return "", false
	}

	return owner, true
}

func (h *Handler) publicFailure(c *gin.Context, err error) {
	if problemStatus(err) == http.StatusNotFound {
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)

		return
	}

	httpproblem.AbortError(c, problemStatus(err), publicError(err))
}

func (h *Handler) publicLists(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	lists, err := h.portal.Lists(c.Request.Context(), owner)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	out := make([]publicListJSON, 0, len(lists))

	for _, list := range lists {
		statuses := make([]publicStatusJSON, 0, len(list.Statuses))
		for _, status := range list.Statuses {
			statuses = append(statuses, publicStatusOf(status))
		}

		out = append(out, publicListJSON{
			ID:              list.ID,
			Name:            list.Name,
			Description:     list.Description,
			Icon:            list.Icon,
			Color:           list.Color,
			Statuses:        statuses,
			Types:           list.Types,
			AcceptsRequests: list.AcceptsRequests,
			AcceptsComments: list.AcceptsComments,
			RulesURL:        list.RulesURL,
			Views:           publicViewsOf(list.Views),
		})
	}

	c.JSON(http.StatusOK, out)
}

func (h *Handler) publicItems(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))

	page, err := h.portal.ItemsPageSorted(
		c.Request.Context(), owner, c.Param("id"), c.Query("status"), c.Query("view"),
		c.Query("sort") == "votes",
		limit, c.Query("cursor"),
	)
	if err == nil {
		page.Items, err = h.portal.MarkVoted(c.Request.Context(), owner, h.visitorID(c), page.Items)
	}

	if err != nil {
		h.publicFailure(c, err)

		return
	}

	out := make([]publicItemJSON, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, publicItemOf(item))
	}

	c.JSON(http.StatusOK, publicItemPageJSON{Items: out, Total: page.Total, NextCursor: page.NextCursor})
}

func (h *Handler) publicItem(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	item, err := h.portal.Item(c.Request.Context(), owner, c.Param("id"))
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	c.JSON(http.StatusOK, publicItemOf(item))
}
