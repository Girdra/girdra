package api

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/portal"
)

const maxRequestBody = 16 << 10

type publicRequestBody struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Contact     string `json:"contact"`
	Website     string `json:"website"`
	// CaptchaToken is the answer of the Turnstile challenge, when the portal uses one.
	CaptchaToken string `json:"captchaToken"`
}

type myRequestJSON struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	Status    string    `json:"status,omitempty"`
	PublicID  string    `json:"publicId,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func myRequestOf(value portal.MyRequest) myRequestJSON {
	return myRequestJSON{
		ID: value.ID, Title: value.Title, State: string(value.State), Status: value.Status,
		PublicID: value.PublicID, Reason: value.Reason, CreatedAt: value.CreatedAt,
	}
}

// sameOrigin refuses a write that another site sends with the cookie of a
// visitor: the browser tells where a request comes from, and it must be here.
func sameOrigin(c *gin.Context) bool {
	origin := c.GetHeader("Origin")
	if origin == "" {
		return true
	}

	parsed, err := url.Parse(origin)

	return err == nil && parsed.Host == c.Request.Host
}

// requireVisitor answers 401 when nobody is signed in to the portal.
func (h *Handler) requireVisitor(c *gin.Context) (portal.Requester, bool) {
	if !h.onPortalHost(c) || !sameOrigin(c) {
		httpproblem.Abort(c, http.StatusNotFound, message.NotFound)

		return portal.Requester{}, false
	}

	value, ok := h.currentVisitor(c)
	if !ok {
		httpproblem.Abort(c, http.StatusUnauthorized, message.PortalSignInRequired)

		return portal.Requester{}, false
	}

	return portal.Requester{ID: value.ID, Login: value.Login}, true
}

func (h *Handler) registerPortalRequests(group *gin.RouterGroup) {
	group.POST("/lists/:id/requests", h.publicSubmitRequest)
	group.GET("/requests/mine", h.publicMyRequests)
}

func (h *Handler) publicSubmitRequest(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireVisitor(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBody)

	var body publicRequestBody
	if err := c.ShouldBindJSON(&body); err != nil {
		h.publicFailure(c, message.PortalRequestInvalid.As(domain.ErrInvalid))

		return
	}

	created, err := h.portal.SubmitRequest(
		c.Request.Context(), owner, who, c.ClientIP(), c.Param("id"),
		portal.RequestInput{
			Title: body.Title, Description: body.Description, Contact: body.Contact, Website: body.Website,
			CaptchaToken: body.CaptchaToken,
		},
	)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	c.JSON(http.StatusCreated, myRequestOf(created))
}

func (h *Handler) publicMyRequests(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireVisitor(c)
	if !ok {
		return
	}

	values, err := h.portal.MyRequests(c.Request.Context(), owner, who.ID)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	out := make([]myRequestJSON, 0, len(values))
	for _, value := range values {
		out = append(out, myRequestOf(value))
	}

	c.JSON(http.StatusOK, out)
}

// The moderation queue of the owner.

type requestQueueBody struct {
	ID           string    `json:"id"`
	ItemID       string    `json:"itemId"`
	ListName     string    `json:"listName"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	VisitorLogin string    `json:"visitorLogin"`
	Contact      string    `json:"contact,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

type (
	requestQueueOutput struct{ Body []requestQueueBody }
	requestPath        struct {
		ID string `path:"id"`
	}
	requestRejectInput struct {
		ID   string `path:"id"`
		Body struct {
			Reason string `json:"reason" maxLength:"500" minLength:"1"`
		}
	}
	requestMergeInput struct {
		ID   string `path:"id"`
		Body struct {
			Item string `json:"item" maxLength:"100" minLength:"1"`
		}
	}
	requestDecisionBody struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	requestDecisionOutput struct{ Body requestDecisionBody }
)

func (h *Handler) registerPortalRequestsAdmin(api huma.API) {
	// Under /settings, which only the owner reaches.
	reg(api, http.MethodGet, "/api/v1/settings/portal/requests", "list-portal-requests", h.listPortalRequests)
	reg(
		api, http.MethodPost, "/api/v1/settings/portal/requests/{id}/accept",
		"accept-portal-request", h.acceptPortalRequest,
	)
	reg(
		api, http.MethodPost, "/api/v1/settings/portal/requests/{id}/reject",
		"reject-portal-request", h.rejectPortalRequest,
	)
	reg(
		api, http.MethodPost, "/api/v1/settings/portal/requests/{id}/merge",
		"merge-portal-request", h.mergePortalRequest,
	)
}

func (h *Handler) listPortalRequests(ctx context.Context, _ *struct{}) (*requestQueueOutput, error) {
	if h.portal == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.portal.PendingRequests(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	out := make([]requestQueueBody, 0, len(values))
	for _, value := range values {
		out = append(out, requestQueueBody{
			ID: value.ID, ItemID: value.ItemID, ListName: value.ListName, Title: value.Title,
			Description: value.Description, VisitorLogin: value.VisitorLogin, Contact: value.Contact,
			CreatedAt: value.CreatedAt,
		})
	}

	return &requestQueueOutput{Body: out}, nil
}

func (h *Handler) decision(value portal.Request, err error) (*requestDecisionOutput, error) {
	if err != nil {
		return nil, problem(err)
	}

	return &requestDecisionOutput{Body: requestDecisionBody{ID: value.ID, State: string(value.State)}}, nil
}

func (h *Handler) acceptPortalRequest(ctx context.Context, input *requestPath) (*requestDecisionOutput, error) {
	owner, err := h.portalOwner()
	if err != nil {
		return nil, err
	}

	return h.decision(h.portal.AcceptRequest(ctx, owner, input.ID))
}

func (h *Handler) rejectPortalRequest(ctx context.Context, input *requestRejectInput) (*requestDecisionOutput, error) {
	owner, err := h.portalOwner()
	if err != nil {
		return nil, err
	}

	return h.decision(h.portal.RejectRequest(ctx, owner, input.ID, input.Body.Reason))
}

func (h *Handler) mergePortalRequest(ctx context.Context, input *requestMergeInput) (*requestDecisionOutput, error) {
	owner, err := h.portalOwner()
	if err != nil {
		return nil, err
	}

	return h.decision(h.portal.MergeRequest(ctx, owner, input.ID, input.Body.Item))
}

func (h *Handler) portalOwner() (string, error) {
	if h.portal == nil {
		return "", problem(domain.ErrNotFound)
	}

	return h.currentUserID()
}
