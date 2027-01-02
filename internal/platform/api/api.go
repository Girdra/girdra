package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humagin"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/apps"
	"go.girdra.dev/girdra/internal/assignment"
	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/selfupdate"

	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/migrationalert"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/option"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/logging"
	platformmcp "go.girdra.dev/girdra/internal/platform/mcp"
	platformoauth "go.girdra.dev/girdra/internal/platform/oauth"
	"go.girdra.dev/girdra/internal/platform/webproxy"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/push"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/starter"
	"go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
)

const (
	workflowTag = "Workflows"
	// cacheControlNoStore keeps authenticated and per-user payloads out of every cache.
	cacheControlNoStore = "no-store"
	auditOutcomeFailure = "failure"
	auditOutcomeSuccess = "success"
	// secretModeKeep leaves a stored secret untouched on a runtime settings update.
	secretModeKeep = "keep"
	// schemeHTTP is only accepted for loopback callbacks and local development.
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

type toolWorkspaceValidator interface {
	GetSpace(context.Context, string, string) (productivity.Space, error)
}

type Handler struct {
	options        *option.Service
	recurrences    *recurrence.Service
	itemCompletion *itemcompletion.Service

	settings      *settings.Controller
	attachments   *attachment.Service
	localStorage  localStorageChecker
	securityAudit *securityaudit.Service

	notifications             *notification.Service
	subscriptions             *push.Service
	mailAlerts                *migrationalert.Service
	productivity              *productivity.Service
	productivityConfiguration *productivity.ConfigurationService
	organization              *productivity.OrganizationService
	globalSearch              interface {
		SearchItems(context.Context, string, string, string, string, string, bool) ([]productivity.SearchResult, error)
	}
	connectors             *connector.Service
	githubIssueLinks       *github.IssueLinkService
	githubIssueLocksMu     sync.Mutex
	githubIssueLocks       map[string]*githubIssueSyncLock
	githubPullRequestLinks *github.PullRequestLinkService
	githubPullRequests     github.PullRequestRepository
	githubSyncErrors       github.SyncErrorRepository
	githubActions          github.ActionStore
	githubJobRefreshMu     sync.Mutex
	githubJobRefreshes     map[int64]time.Time
	githubAPIBaseURL       string
	githubOAuthBaseURL     string
	visitors               visitorAuth
	githubRuns             githubSyncRuns
	workflows              *workflow.Service
	tools                  tools.Registry
	toolWorkspaces         toolWorkspaceValidator
	liveHub                *live.Hub
	syncJournal            syncJournalReader
	syncSnapshot           *SyncSnapshotRefresher
	syncWakeupHub          *live.WakeupHub
	githubEvents           github.EventRepository
	apps                   *apps.Service
	selfUpdate             *selfupdate.Service
	portal                 *portal.Service
	household              *household.Service
	accounts               *account.Service
	checkIssuer            func(context.Context, string) error
	oidcApplications       *oidcclient.Service
	assignment             *assignment.Service
	access                 *access.Service
	calendar               *calendar.Service
	starter                *starter.Service
	readiness              readinessChecker
	httpMetrics            gin.HandlerFunc
}

// localStorageChecker reports whether attachments can be written on disk.
type localStorageChecker interface{ Check() error }

func ConfigureLocalStorage(h *Handler, checker localStorageChecker) { h.localStorage = checker }

// ConfigureSignIn lets the runtime settings check the sign-in methods.
func ConfigureSignIn(
	h *Handler,
	accounts *account.Service,
	checkIssuer func(context.Context, string) error,
) {
	h.accounts, h.checkIssuer = accounts, checkIssuer
}

func ConfigureOIDCApplications(h *Handler, service *oidcclient.Service) {
	h.oidcApplications = service
}

func ConfigureWorkflows(h *Handler, service *workflow.Service) { h.workflows = service }
func ConfigureTools(h *Handler, registry tools.Registry, workspaces toolWorkspaceValidator) {
	h.tools = registry
	h.toolWorkspaces = workspaces
}

func ConfigureProductivity(h *Handler, service *productivity.Service) {
	h.productivity = service
}

func ConfigureProductivityConfiguration(h *Handler, service *productivity.ConfigurationService) {
	h.productivityConfiguration = service
}

func ConfigureOrganization(h *Handler, service *productivity.OrganizationService) {
	h.organization = service
}

func ConfigureGlobalSearch(h *Handler, repository interface {
	SearchItems(context.Context, string, string, string, string, string, bool) ([]productivity.SearchResult, error)
},
) {
	h.globalSearch = repository
}

func ConfigureGitHubEvents(h *Handler, events github.EventRepository) {
	h.githubEvents = events
}

func ConfigureGitHubIssueLinks(h *Handler, links *github.IssueLinkService) {
	h.githubIssueLinks = links
}

func ConfigureGitHubPullRequestLinks(h *Handler, links *github.PullRequestLinkService) {
	h.githubPullRequestLinks = links
}

func ConfigureGitHubPullRequests(h *Handler, repository github.PullRequestRepository) {
	h.githubPullRequests = repository
}

func ConfigureGitHubSyncErrors(h *Handler, repository github.SyncErrorRepository) {
	h.githubSyncErrors = repository
}

func ConfigureRecurrence(h *Handler, service *recurrence.Service) {
	h.recurrences = service
}

func ConfigureItemCompletion(h *Handler, service *itemcompletion.Service) {
	h.itemCompletion = service
}

func NewHandler(
	options *option.Service,
	runtime *settings.Controller,
	attachments *attachment.Service,
	notifications *notification.Service,
	subscriptions *push.Service,
	mailAlerts *migrationalert.Service,
	audit *securityaudit.Service,
) *Handler {
	return &Handler{
		options:       options,
		settings:      runtime,
		securityAudit: audit,
		attachments:   attachments,
		notifications: notifications,
		subscriptions: subscriptions,
		mailAlerts:    mailAlerts,
	}
}

func mutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func auditAction(method, route string) string {
	route = strings.ToLower(route)
	switch {
	case strings.Contains(route, "settings"):
		return "settings.update"
	case strings.Contains(route, "export"):
		return "data.export"
	case method == http.MethodDelete || strings.Contains(route, "archive"):
		return "data.delete"
	default:
		return ""
	}
}

func isExportPath(route string) bool {
	return strings.Contains(strings.ToLower(route), "export")
}

func (h *Handler) auditSensitiveRequest(c *gin.Context) bool {
	if h.securityAudit == nil ||
		!mutatingMethod(c.Request.Method) && !isExportPath(c.Request.URL.Path) {
		return true
	}

	owner, authenticated := c.Get("user_email")
	if !authenticated {
		return true
	}

	action := auditAction(c.Request.Method, c.Request.URL.Path)
	if action == "" {
		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	err := h.securityAudit.Record(ctx, fmt.Sprint(owner), "user", action, c.FullPath(), "started")

	cancel()

	if err == nil {
		return true
	}

	httpproblem.Abort(c, http.StatusServiceUnavailable, message.AuditUnavailable)

	return false
}

func NewRouter(
	cfg config.Config,
	logger *zap.Logger,
	authn *auth.Manager,
	h *Handler,
) *gin.Engine {
	return newRouter(cfg, logger, authn, nil, nil, h)
}

func NewFullRouter(
	cfg config.Config,
	logger *zap.Logger,
	authn *auth.Manager,
	oauth *platformoauth.Handler,
	mcpServer *platformmcp.Services,
	h *Handler,
	hub *live.Hub,
) *gin.Engine {
	h.liveHub = hub

	return newRouter(cfg, logger, authn, oauth, mcpServer, h)
}

func protectedAPIRequests(authn *auth.Manager, h *Handler) gin.HandlerFunc {
	protect := authn.Middleware()

	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/v1") {
			c.Next()

			return
		}

		owner, err := h.currentUserID()
		if err == nil {
			c.Request = c.Request.WithContext(ownerscope.WithOwner(c.Request.Context(), owner))
		}

		protect(c)
		recordAPIWriteOutcome(c, h, owner)
	}
}

func recordAPIWriteOutcome(c *gin.Context, h *Handler, owner string) {
	if h.securityAudit == nil {
		return
	}

	if _, authenticated := c.Get("user_email"); !authenticated {
		return
	}

	if !mutatingMethod(c.Request.Method) && !isExportPath(c.Request.URL.Path) {
		return
	}

	action := auditAction(c.Request.Method, c.Request.URL.Path)
	if action == "" {
		return
	}

	outcome := auditOutcomeSuccess
	if c.Writer.Status() >= http.StatusBadRequest {
		outcome = auditOutcomeFailure
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_ = h.securityAudit.Record(ctx, owner, "user", action, c.FullPath(), outcome)
}

func runtimeSecurityMiddleware(authn *auth.Manager, h *Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1") &&
			!h.auditSensitiveRequest(c) {
			return
		}

		if !isRuntimeSettingsWrite(c) {
			c.Next()

			return
		}

		if !validRuntimeSettingsRequest(c, authn) {
			return
		}

		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		c.Next()
	}
}

func isRuntimeSettingsWrite(c *gin.Context) bool {
	return c.Request.Method == http.MethodPut &&
		c.Request.URL.Path == "/api/v1/settings/runtime"
}

func validRuntimeSettingsRequest(c *gin.Context, authn *auth.Manager) bool {
	snapshot := authn.Controller().Current()
	if snapshot != nil &&
		validSettingsOrigin(c.GetHeader("Origin"), snapshot.State.Settings) {
		return true
	}

	httpproblem.Abort(c, http.StatusForbidden, message.OriginMismatch)

	return false
}

func newRouter(
	cfg config.Config,
	logger *zap.Logger,
	authn *auth.Manager,
	oauth *platformoauth.Handler,
	mcpServer *platformmcp.Services,
	h *Handler,
) *gin.Engine {
	if cfg.Production() {
		gin.SetMode(gin.ReleaseMode)
	}

	if cfg.Production() && cfg.AllowInsecureHTTP {
		logger.Warn("ALLOW_INSECURE_HTTP is enabled: plain HTTP sessions use cookies without the Secure attribute, " +
			"readable by anyone on the network; passkeys, push notifications and offline mode need HTTPS")
	}

	r := gin.New()
	webproxy.Trust(r)
	r.Use(
		logging.CorrelationID(),
		logging.Access(logger),
	)

	if h.httpMetrics != nil {
		r.Use(h.httpMetrics)
	}

	r.Use(logging.Recovery(logger))
	r.Use(h.portalHostGate())
	r.GET("/health", health(cfg.Version))
	r.GET("/ready", h.ready)
	authn.Register(r)
	r.GET("/api/auth/audit", authn.Middleware(), ownerOnly(), h.listSecurityAudit)
	r.GET("/api/github/callback", h.githubCallback)
	r.GET("/api/sso/callback", h.githubCallback)
	r.GET("/api/github/app-manifest/callback", h.githubAppManifestCallback)
	r.POST("/api/github/webhook", h.githubWebhook)
	h.registerUpdateAgent(r)
	h.registerPortalPublic(r)
	h.registerCalendarFeed(r)

	if oauth != nil && mcpServer != nil {
		oauth.Register(r)
		mcpHandlers := []gin.HandlerFunc{
			oauth.Enabled(),
			oauth.ValidateMCPOrigin(),
			oauth.Bearer(),
			gin.WrapH(mcpServer.Handler()),
		}
		r.GET("/mcp", mcpHandlers...)
		r.POST("/mcp", mcpHandlers...)
		r.DELETE("/mcp", mcpHandlers...)
	}

	r.Use(protectedAPIRequests(authn, h))
	r.Use(householdAccessGate())
	r.Use(runtimeSecurityMiddleware(authn, h))

	if h.liveHub != nil {
		RegisterLiveEvents(
			r.Group("/api/v1"),
			h.liveHub,
			func(c *gin.Context) (string, error) { return h.currentUserID() },
		)
	}

	if h.syncJournal != nil {
		RegisterSyncEvents(
			r.Group("/api/v1"),
			h.syncJournal,
			func(c *gin.Context) (string, error) { return h.currentUserID() },
		)
	}

	if h.syncSnapshot != nil {
		RegisterSyncSnapshot(
			r.Group("/api/v1"),
			h.syncSnapshot,
			func(c *gin.Context) (string, error) { return h.currentUserID() },
		)
	}

	if h.settings != nil {
		RegisterSyncCacheKey(
			r.Group("/api/v1"),
			func() string {
				current := h.settings.Current()
				if current == nil {
					return ""
				}

				return current.State.Settings.SessionSecret
			},
			func(c *gin.Context) (string, error) { return h.currentUserID() },
		)
	}

	if h.syncJournal != nil && h.syncWakeupHub != nil {
		RegisterSyncEventStream(
			r.Group("/api/v1"),
			h.syncJournal,
			h.syncWakeupHub,
			func(c *gin.Context) (string, error) { return h.currentUserID() },
			func(ownerID, workspaceID string) {
				if h.syncSnapshot != nil {
					h.syncSnapshot.touch(ownerID, workspaceID)
				}
			},
		)
	}

	apiConfig := huma.DefaultConfig("Girdra API", "1.0.0")
	apiConfig.DocsPath = "/api/docs"
	apiConfig.DocsRenderer = huma.DocsRendererSwaggerUI
	apiConfig.DocsRendererConfig = map[string]any{
		"defaultModelsExpandDepth": -1,
		"docExpansion":             "list",
		"filter":                   true,
		"persistAuthorization":     true,
		"tryItOutEnabled":          true,
	}
	apiConfig.OpenAPIPath = "/api/openapi"
	apiConfig.SchemasPath = "/api/schemas"
	apiConfig.RejectUnknownQueryParameters = true
	apiConfig.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Access token returned by POST /api/auth/refresh after sign-in.",
		},
	}
	apiConfig.Security = []map[string][]string{{"bearerAuth": {}}}
	apiConfig.Tags = openAPITags()
	humaAPI := humagin.New(r, apiConfig)
	h.register(humaAPI)
	h.registerTools(humaAPI)
	h.registerAttachmentUploads(r)

	return r
}

func (h *Handler) register(api huma.API) {
	h.registerHousehold(api)
	h.registerAccess(api)
	h.registerAssignment(api)
	h.registerConnectors(api)
	h.registerGitHubLinks(api)
	h.registerGitHubPullRequests(api)
	h.registerGitHubOAuth(api)
	h.registerGitHubManifest(api)
	h.registerGitHubConnectorOptions(api)
	h.registerWorkflows(api)
	h.registerOptions(api)
	h.registerRecurrence(api)
	h.registerTaskTypes(api)
	h.registerItemTemplates(api)
	h.registerProductivityInstall(api)
	h.registerSavedViews(api)
	h.registerDashboards(api)
	h.registerFollowUpLists(api)
	h.registerOrganization(api)
	h.registerNotifications(api)
	h.registerSelfUpdate(api)
	h.registerPortal(api)
	h.registerSettings(api)
	h.registerAttachments(api)
}

func reg[I, O any](
	api huma.API,
	method, path, id string,
	fn func(context.Context, *I) (*O, error),
) {
	huma.Register(api, huma.Operation{
		Method:        method,
		Path:          path,
		OperationID:   id,
		Tags:          []string{openAPITagForPath(path)},
		DefaultStatus: statusFor(id),
	}, fn)
}

func openAPITags() []*huma.Tag {
	return []*huma.Tag{
		{
			Name:        "Options",
			Description: "Reusable options.",
		},
		{
			Name:        "Notifications",
			Description: "Notifications and Web Push subscriptions.",
		},
		{
			Name:        "Attachments",
			Description: "Metadata and archiving of attachments.",
		},
		{
			Name:        "Settings",
			Description: "Runtime configuration of the application.",
		},
		{Name: "Members", Description: "Accounts and access to applications and lists."},
	}
}

func openAPITagForPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/options"):
		return "Options"
	case strings.HasPrefix(path, "/api/v1/notifications") || strings.HasPrefix(path, "/api/v1/notification-subscriptions"):
		return "Notifications"
	case strings.HasPrefix(path, "/api/v1/attachments"):
		return "Attachments"
	case strings.HasPrefix(path, "/api/v1/household") || strings.HasPrefix(path, "/api/v1/access"):
		return "Members"
	case strings.HasPrefix(path, "/api/v1/settings") || strings.HasPrefix(path, "/api/v1/apps"):
		return "Settings"
	default:
		return "Other"
	}
}

func statusFor(operationID string) int {
	switch operationID {
	case "create-option", "create-productivity-dashboard":
		return http.StatusCreated
	default:
		return http.StatusOK
	}
}

func problem(err error) error {
	return httpproblem.From(problemStatus(err), publicError(err), err)
}

// problemStatus is the HTTP status of a domain error.
func problemStatus(err error) int {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrConflict),
		errors.Is(err, domain.ErrArchived),
		errors.Is(err, domain.ErrNotArchived),
		errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict
	case errors.Is(err, domain.ErrInvalid):
		return http.StatusUnprocessableEntity
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// publicError hides the cause of an internal error, which only the log gives.
func publicError(err error) error {
	if problemStatus(err) == http.StatusInternalServerError {
		return message.InternalError.New()
	}

	return err
}
