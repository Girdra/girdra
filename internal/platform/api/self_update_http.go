package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/selfupdate"
)

// ConfigureSelfUpdate wires the update check and the deployment requests.
func ConfigureSelfUpdate(h *Handler, service *selfupdate.Service) { h.selfUpdate = service }

type updateRequestBody struct {
	Version     string    `json:"version"`
	Status      string    `json:"status"`
	Message     string    `json:"message"`
	RequestedBy string    `json:"requestedBy"`
	RequestedAt time.Time `json:"requestedAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type updateStatusBody struct {
	Enabled         bool               `json:"enabled"`
	Current         string             `json:"current"`
	Latest          string             `json:"latest"`
	ReleaseURL      string             `json:"releaseUrl"`
	UpdateAvailable bool               `json:"updateAvailable"`
	CheckFailed     bool               `json:"checkFailed"`
	AgentConfigured bool               `json:"agentConfigured"`
	AgentSeenAt     *time.Time         `json:"agentSeenAt,omitempty"`
	Request         *updateRequestBody `json:"request,omitempty"`
}

type updateStatusOutput struct{ Body updateStatusBody }

func updateStatusResponse(value selfupdate.Status) *updateStatusOutput {
	body := updateStatusBody{
		Enabled: value.Enabled, Current: value.Current, Latest: value.Latest, ReleaseURL: value.ReleaseURL,
		UpdateAvailable: value.UpdateAvailable, CheckFailed: value.CheckFailed, AgentConfigured: value.AgentConfigured,
	}

	if !value.AgentSeenAt.IsZero() {
		seen := value.AgentSeenAt
		body.AgentSeenAt = &seen
	}

	if request := value.Request; request != nil {
		body.Request = &updateRequestBody{
			Version: request.Version, Status: request.Status, Message: request.Message,
			RequestedBy: request.RequestedBy, RequestedAt: request.RequestedAt, UpdatedAt: request.UpdatedAt,
		}
	}

	return &updateStatusOutput{Body: body}
}

func (h *Handler) registerSelfUpdate(api huma.API) {
	// Under /settings, which administrators cannot reach: only the owner deploys.
	reg(api, http.MethodGet, "/api/v1/settings/updates", "get-update-status", h.getUpdateStatus)
	reg(api, http.MethodPost, "/api/v1/settings/updates/deploy", "request-update-deployment", h.requestUpdate)
}

func (h *Handler) getUpdateStatus(ctx context.Context, _ *struct{}) (*updateStatusOutput, error) {
	if h.selfUpdate == nil {
		return nil, problem(domain.ErrNotFound)
	}

	value, err := h.selfUpdate.Status(ctx)
	if err != nil {
		return nil, problem(err)
	}

	return updateStatusResponse(value), nil
}

func (h *Handler) requestUpdate(ctx context.Context, _ *struct{}) (*updateStatusOutput, error) {
	if h.selfUpdate == nil {
		return nil, problem(domain.ErrNotFound)
	}

	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	value, err := h.selfUpdate.RequestDeploy(ctx, userID)
	if err != nil {
		return nil, problem(err)
	}

	return updateStatusResponse(value), nil
}

// registerUpdateAgent serves the host agent. These routes sit outside the
// session: the agent has no account, only the shared token.
func (h *Handler) registerUpdateAgent(r *gin.Engine) {
	group := r.Group("/api/agent/updates", h.updateAgentAuth())
	group.GET("", h.updateAgentPending)
	group.POST("/report", h.updateAgentReport)
}

func (h *Handler) updateAgentAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if h.selfUpdate == nil || !ok || !h.selfUpdate.AuthorizeAgent(strings.TrimSpace(token)) {
			c.Header("Cache-Control", cacheControlNoStore)
			httpproblem.Abort(c, http.StatusUnauthorized, message.Unauthenticated)

			return
		}

		c.Header("Cache-Control", cacheControlNoStore)
		c.Next()
	}
}

func (h *Handler) updateAgentPending(c *gin.Context) {
	request, err := h.selfUpdate.Pending(c.Request.Context())
	if err != nil {
		httpproblem.AbortError(c, problemStatus(err), publicError(err))

		return
	}

	if request == nil {
		c.JSON(http.StatusOK, gin.H{"pending": false})

		return
	}

	c.JSON(http.StatusOK, gin.H{"pending": true, "version": request.Version, "requestedAt": request.RequestedAt})
}

func (h *Handler) updateAgentReport(c *gin.Context) {
	var body struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}

	if err := c.ShouldBindJSON(&body); err != nil {
		httpproblem.Abort(c, http.StatusBadRequest, message.UpdateStatusInvalid)

		return
	}

	if err := h.selfUpdate.Report(c.Request.Context(), body.Status, body.Message); err != nil {
		httpproblem.AbortError(c, problemStatus(err), publicError(err))

		return
	}

	c.Status(http.StatusNoContent)
}
