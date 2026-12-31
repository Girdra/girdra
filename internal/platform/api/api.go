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

	"girdra.dev/girdra/internal/access"
	"girdra.dev/girdra/internal/account"
	"girdra.dev/girdra/internal/apps"
	"girdra.dev/girdra/internal/assignment"
	"girdra.dev/girdra/internal/attachment"
	"girdra.dev/girdra/internal/calendar"
	"girdra.dev/girdra/internal/connector"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/github"
	"girdra.dev/girdra/internal/household"
	"girdra.dev/girdra/internal/itemcompletion"
	"girdra.dev/girdra/internal/live"
	"girdra.dev/girdra/internal/platform/httpproblem"
	"girdra.dev/girdra/internal/recurrence"

	"girdra.dev/girdra/internal/migrationalert"
	"girdra.dev/girdra/internal/notification"
	"girdra.dev/girdra/internal/oidcclient"
	"girdra.dev/girdra/internal/option"
	"girdra.dev/girdra/internal/ownerscope"
	"girdra.dev/girdra/internal/platform/auth"
	"girdra.dev/girdra/internal/platform/config"
	"girdra.dev/girdra/internal/platform/logging"
	platformmcp "girdra.dev/girdra/internal/platform/mcp"
	platformoauth "girdra.dev/girdra/internal/platform/oauth"
	"girdra.dev/girdra/internal/platform/webproxy"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/push"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"girdra.dev/girdra/internal/starter"
	"girdra.dev/girdra/internal/tools"
	"girdra.dev/girdra/internal/workflow"
	"go.uber.org/zap"
)

const (
	workflowTag = "Workflows"
	// cacheControlNoStore keeps authenticated and per-user payloads out of every cache.
	cacheControlNoStore = "no-store"
	// detailInternalError is the problem detail returned when no safe cause can be shown.
	detailInternalError = "Une erreur interne est survenue."
	// detailForbidden is returned when the connected member may not use a route.
	detailForbidden     = "Cette action est réservée aux personnes à qui l’élément a été partagé ou aux administrateurs du foyer."
	auditOutcomeFailure = "failure"
	auditOutcomeSuccess = "success"
	// secretModeKeep leaves a stored secret untouched on a runtime settings update.
	secretModeKeep = "keep"
	// schemeHTTP is only accepted for loopback callbacks and local development.
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	keyDetail   = "detail"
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

	c.AbortWithStatusJSON(
		http.StatusServiceUnavailable,
		gin.H{keyDetail: "L’action est temporairement indisponible car le journal de sécurité ne répond pas."},
	)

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

	httpproblem.Abort(
		c,
		http.StatusForbidden,
		"Origine refusée",
		"L’origine de la requête ne correspond pas au domaine actif.",
	)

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
	r.GET("/health", health(cfg.Version))
	r.GET("/ready", h.ready)
	authn.Register(r)
	r.GET("/api/auth/audit", authn.Middleware(), ownerOnly(), h.listSecurityAudit)
	r.GET("/api/github/callback", h.githubCallback)
	r.GET("/api/sso/callback", h.githubCallback)
	r.GET("/api/github/app-manifest/callback", h.githubAppManifestCallback)
	r.POST("/api/github/webhook", h.githubWebhook)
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
			Description:  "Jeton d’accès retourné par POST /api/auth/refresh après connexion à l’application.",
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
			Name:        "Référentiel",
			Description: "Options métier génériques.",
		},
		{
			Name:        "Notifications",
			Description: "Notifications et souscriptions Web Push.",
		},
		{
			Name:        "Documents",
			Description: "Métadonnées et archivage des pièces jointes.",
		},
		{
			Name:        "Paramètres",
			Description: "Configuration runtime de l’application.",
		},
		{Name: "Utilisateurs", Description: "Comptes et accès aux applications et aux listes."},
	}
}

func openAPITagForPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/options"):
		return "Référentiel"
	case strings.HasPrefix(path, "/api/v1/notifications") || strings.HasPrefix(path, "/api/v1/notification-subscriptions"):
		return "Notifications"
	case strings.HasPrefix(path, "/api/v1/attachments"):
		return "Documents"
	case strings.HasPrefix(path, "/api/v1/household") || strings.HasPrefix(path, "/api/v1/access"):
		return "Utilisateurs"
	case strings.HasPrefix(path, "/api/v1/settings") || strings.HasPrefix(path, "/api/v1/apps"):
		return "Paramètres"
	default:
		return "Autres"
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
	status := http.StatusInternalServerError
	detail := detailInternalError

	switch {
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		detail = "Ressource introuvable."
	case errors.Is(err, domain.ErrConflict),
		errors.Is(err, domain.ErrArchived),
		errors.Is(err, domain.ErrNotArchived),
		errors.Is(err, domain.ErrInvalidTransition):
		status = http.StatusConflict
		detail = domain.UserMessage(err)
	case errors.Is(err, domain.ErrInvalid):
		status = http.StatusUnprocessableEntity
		detail = domain.UserMessage(err)
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
		detail = detailForbidden
	}

	return huma.NewError(status, detail, err)
}
