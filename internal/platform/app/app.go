package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/apps"
	"go.girdra.dev/girdra/internal/assignment"
	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/selfupdate"
	"go.girdra.dev/girdra/internal/visitor"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/migrationalert"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/option"
	"go.girdra.dev/girdra/internal/platform/api"
	"go.girdra.dev/girdra/internal/platform/auth"

	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/disk"
	"go.girdra.dev/girdra/internal/platform/logging"
	platformmcp "go.girdra.dev/girdra/internal/platform/mcp"
	"go.girdra.dev/girdra/internal/platform/metrics"
	platformmigrations "go.girdra.dev/girdra/internal/platform/migrations"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	platformoauth "go.girdra.dev/girdra/internal/platform/oauth"
	"go.girdra.dev/girdra/internal/platform/storage"
	platformwebpush "go.girdra.dev/girdra/internal/platform/webpush"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/push"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
	"go.girdra.dev/girdra/internal/starter"
	"go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
	"go.girdra.dev/girdra/internal/workflowtools"
)

func NewHTTPServer(cfg config.Config, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func NewRuntimeController(
	service *settings.Service,
	builder *auth.Builder,
	cfg config.Config,
	logger *zap.Logger,
) *settings.Controller {
	return settings.NewController(service, builder, logger, cfg.Environment)
}

func NewSetupService(
	repository setup.Repository,
	accounts *account.Service,
	configuration *settings.Service,
	controller *settings.Controller,
	content *starter.Service,
	audit *securityaudit.Service,
	cfg config.Config,
	logger *zap.Logger,
) *setup.Service {
	return setup.NewService(repository, accounts, configuration, controller, content, audit, logger, setup.Options{
		Environment: cfg.Environment, AllowInsecureHTTP: cfg.AllowInsecureHTTP, SettingsKeyFile: cfg.SettingsKeyFile,
	})
}

// OpenSetup starts the installation of an empty instance. It runs once the
// settings are loaded and before the HTTP server starts.
func OpenSetup(lc fx.Lifecycle, authn *auth.Manager, service *setup.Service) {
	authn.SetSetup(service)
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		service.Open()

		return nil
	}})
}

func NewConnectorService(
	repository connector.Repository,
	clock domain.Clock,
	runtime *settings.Controller,
) *connector.Service {
	return connector.NewServiceWithSecretBox(
		repository,
		clock,
		connector.NewVersionedSecretBox(func() []connector.SecretKey {
			current := runtime.Current()
			if current == nil {
				return nil
			}

			settings := current.State.Settings

			keys := make([]connector.SecretKey, 0, len(settings.ConnectorEncryptionKeys)+1)
			for version, value := range settings.ConnectorEncryptionKeys {
				parsed, err := strconv.ParseUint(version, 10, 64)
				if err == nil {
					keys = append(keys, connector.SecretKey{Version: parsed, Value: value})
				}
			}

			if len(keys) == 0 && settings.ConnectorEncryptionSecret != "" {
				keys = append(keys, connector.SecretKey{
					Version: settings.ConnectorEncryptionSecretVersion,
					Value:   settings.ConnectorEncryptionSecret,
				})
			}

			slices.SortFunc(keys, func(a, b connector.SecretKey) int {
				return cmp.Compare(b.Version, a.Version)
			})

			return keys
		}),
	)
}

func RunHTTP(
	lc fx.Lifecycle,
	shutdowner fx.Shutdowner,
	server *http.Server,
	logger *zap.Logger,
) {
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				logger.Info(
					"HTTP server starting",
					zap.String("address", server.Addr),
				)

				if err := server.ListenAndServe(); err != nil &&
					!errors.Is(err, http.ErrServerClosed) {
					logger.Error(
						"HTTP server stopped unexpectedly",
						zap.Error(err),
					)

					if shutdownErr := shutdowner.Shutdown(fx.ExitCode(1)); shutdownErr != nil {
						logger.Error(
							"Fx shutdown failed",
							zap.Error(shutdownErr),
						)
					}
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("HTTP server stopping")

			return server.Shutdown(ctx)
		},
	})
}

func ConfigureProductivityMCP(s *platformmcp.Services, service *productivity.Service) {
	s.WithProductivity(service)
}

func ConfigureProductivityConfigurationMCP(s *platformmcp.Services, service *productivity.ConfigurationService) {
	s.WithProductivityConfiguration(service)
}

func ConfigureOrganizationMCP(
	s *platformmcp.Services,
	service *productivity.OrganizationService,
	cfg config.Config,
) {
	s.WithImportHosts(cfg.ImportURLHosts)
	s.WithOrganization(service)
}

func ConfigureSharedToolsMCP(s *platformmcp.Services, registry tools.Registry) {
	s.WithSharedTools(registry)
}

func ConfigureRecurrenceMCP(s *platformmcp.Services, service *recurrence.Service) {
	s.WithRecurrence(service)
}

func ConfigureItemCompletionMCP(
	s *platformmcp.Services,
	organization *productivity.OrganizationService,
	recurrences *recurrence.Service,
	clock domain.Clock,
) {
	s.WithItemCompletion(itemcompletion.New(organization, recurrences, clock))
}

func ConfigureProductivityHTTP(h *api.Handler, service *productivity.Service) {
	api.ConfigureProductivity(h, service)
}

func ConfigureProductivityConfigurationHTTP(h *api.Handler, service *productivity.ConfigurationService) {
	api.ConfigureProductivityConfiguration(h, service)
}

func ConfigureOrganizationHTTP(h *api.Handler, service *productivity.OrganizationService) {
	api.ConfigureOrganization(h, service)
}

func ConfigureGlobalSearchHTTP(h *api.Handler, repository *platformmongo.ProductivityRepository) {
	api.ConfigureGlobalSearch(h, repository)
}

func ConfigureSyncJournalHTTP(h *api.Handler, journal *platformmongo.SyncJournal) {
	api.ConfigureSyncJournal(h, journal)
}

func NewSyncSnapshotRefresher(
	lifecycle fx.Lifecycle,
	journal *platformmongo.SyncJournal,
	organization *productivity.OrganizationService,
	logger *zap.Logger,
) *api.SyncSnapshotRefresher {
	return api.NewSyncSnapshotRefresher(lifecycle, journal, organization, logger)
}

type SharedTools struct {
	fx.Out
	Registry tools.Registry
	Workflow workflow.ToolRegistry
}

func NewWorkflowTools(
	organization *productivity.OrganizationService,
	inbox *notification.Service,
	results workflowtools.ResultStore,
	issueLinks *github.IssueLinkService,
	pullRequestLinks *github.PullRequestLinkService,
) SharedTools {
	registry := workflowtools.New(organization, inbox, results).
		WithGitHub(issueLinks, pullRequestLinks).
		Tools()

	return SharedTools{Registry: registry, Workflow: registry}
}

func ConfigureWorkflowHTTP(h *api.Handler, service *workflow.Service) {
	api.ConfigureWorkflows(h, service)
}

func ConfigureToolsHTTP(
	h *api.Handler,
	registry tools.Registry,
	organization *productivity.OrganizationService,
) {
	api.ConfigureTools(h, registry, organization)
}

func ConfigureRecurrenceHTTP(h *api.Handler, service *recurrence.Service) {
	api.ConfigureRecurrence(h, service)
}

func ConfigureItemCompletionHTTP(h *api.Handler, service *itemcompletion.Service) {
	api.ConfigureItemCompletion(h, service)
}

type recurrenceTaskExecutor struct {
	organization *productivity.OrganizationService
	recurrences  *recurrence.Service
}

func NewRecurrenceTaskExecutor(
	organization *productivity.OrganizationService,
	recurrences *recurrence.Service,
) recurrence.Executor {
	return recurrenceTaskExecutor{organization: organization, recurrences: recurrences}
}

func (e recurrenceTaskExecutor) Execute(
	ctx context.Context,
	rule recurrence.Rule,
	occurrence recurrence.Occurrence,
) error {
	if rule.Target != recurrence.Task {
		return nil
	}

	next, ok := rule.OccurrenceStart(occurrence.StartAt.Add(time.Nanosecond))
	if !ok {
		return nil
	}

	itemID := rule.ItemID
	if itemID == "" {
		itemID = rule.TargetID
	}

	item, err := e.organization.GetItem(ctx, rule.OwnerID, itemID)
	if err != nil {
		return err
	}

	status, err := e.nextStatus(ctx, rule, item)
	if err != nil {
		return err
	}

	if rule.Strategy == recurrence.ReuseTask {
		item.Status, item.DueAt, item.CompletedAt = status, &next, nil
		_, err = e.organization.UpdateItem(ctx, item)

		return err
	}

	if rule.Strategy != recurrence.NewTask {
		return fmt.Errorf("%w: unknown recurrence strategy", domain.ErrInvalid)
	}

	provenance := "recurrence:" + rule.ID + ":" + occurrence.StartAt.UTC().Format(time.RFC3339Nano)

	items, err := e.organization.ListItems(ctx, rule.OwnerID, rule.ListID, productivity.OrganizationFilter{})
	if err != nil {
		return err
	}

	var nextItem productivity.Item

	for _, candidate := range items {
		if candidate.Provenance == provenance {
			nextItem = candidate

			break
		}
	}

	if nextItem.ID == "" {
		nextItem, err = e.organization.CreateItem(ctx, rule.OwnerID, rule.ListID, productivity.Item{
			Type:        item.Type,
			Title:       item.Title,
			Description: item.Description,
			Status:      status,
			DueAt:       &next,
			ParentID:    item.ParentID,
			Fields:      item.Fields,
			Provenance:  provenance,
		})
		if err != nil {
			return err
		}
	}

	if e.recurrences == nil {
		return nil
	}

	_, err = e.recurrences.RebindTarget(ctx, rule.OwnerID, rule.ID, rule.Version, nextItem.ID)

	return err
}

// nextStatus is the status of the next occurrence: the one chosen in the rule,
// or else the first active status of the list that receives it.
func (e recurrenceTaskExecutor) nextStatus(
	ctx context.Context,
	rule recurrence.Rule,
	item productivity.Item,
) (string, error) {
	if rule.NextStatus != "" {
		return rule.NextStatus, nil
	}

	listID := item.ListID
	if rule.Strategy == recurrence.NewTask {
		listID = rule.ListID
	}

	list, err := e.organization.GetList(ctx, rule.OwnerID, listID)
	if err != nil {
		return "", err
	}

	status := productivity.FirstStatusName(list.EffectiveStatuses(), productivity.StatusActive)
	if status == "" {
		return "", message.StatusActiveMissing.As(domain.ErrInvalid)
	}

	return status, nil
}

func NewResolvedOrganizationService(
	repository productivity.OrganizationRepository,
	clock domain.Clock,
	resolver productivity.SourceResolver,
	inbox *notification.Service,
	jobs job.Repository,
	runner *job.Runner,
) *productivity.OrganizationService {
	service := productivity.NewOrganizationService(repository, clock, resolver)
	if inbox != nil && jobs != nil {
		service.SetDependencyNotifier(dependencyInboxNotifier{jobs: jobs, runner: runner})
	}

	return service
}

func NewResolvedProductivityService(
	views productivity.SavedViewRepository,
	lists productivity.FollowUpListRepository,
	clock domain.Clock,
	resolver productivity.SourceResolver,
) *productivity.Service {
	return productivity.NewService(views, lists, clock, resolver)
}

func NewLiveHub() *live.Hub {
	return live.NewHub(512, 32)
}

func NewSyncWakeupHub(lifecycle fx.Lifecycle) *live.WakeupHub {
	hub := live.NewWakeupHub(256)

	lifecycle.Append(fx.Hook{
		OnStop: func(context.Context) error {
			hub.Close()

			return nil
		},
	})

	return hub
}

func NewLiveChangeStreamInvalidator(
	db *platformmongo.Database,
	hub *live.Hub,
) *platformmongo.ChangeStreamInvalidator {
	return platformmongo.NewChangeStreamInvalidator(
		db,
		func(ctx context.Context, event live.Event) {
			_, _ = hub.Publish(event)
		},
	)
}

func NewSyncEventStreamer(
	db *platformmongo.Database,
	hub *live.WakeupHub,
) *platformmongo.SyncEventStreamer {
	return platformmongo.NewSyncEventStreamer(db, hub)
}

func RunLiveChangeStream(
	lc fx.Lifecycle,
	invalidator *platformmongo.ChangeStreamInvalidator,
	logger *zap.Logger,
) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			runContext, stop := context.WithCancel(context.Background()) //nolint:gosec // Fx calls stop during OnStop.
			cancel = stop

			done = make(chan struct{})
			go func() {
				defer close(done)

				if err := invalidator.Run(runContext); err != nil && runContext.Err() == nil {
					logger.Error("live MongoDB change stream stopped", zap.Error(err))
				}
			}()

			return nil
		},
		OnStop: func(context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()
			<-done

			return nil
		},
	})
}

func RunSyncEventStreamer(
	lifecycle fx.Lifecycle,
	streamer *platformmongo.SyncEventStreamer,
	logger *zap.Logger,
) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			runContext, stop := context.WithCancel(context.Background()) //nolint:gosec // Fx calls stop during OnStop.
			cancel = stop

			done = make(chan struct{})
			go func() {
				defer close(done)

				if err := streamer.Run(runContext); err != nil && runContext.Err() == nil {
					logger.Error("sync journal MongoDB change stream stopped", zap.Error(err))
				}
			}()

			return nil
		},
		OnStop: func(context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()
			<-done

			return nil
		},
	})
}

func RunGitHubWebhookProcessor(
	lc fx.Lifecycle,
	processor *github.WebhookProcessor,
	handler *api.Handler,
) {
	// The handler projects each delivery into the local read models (cards,
	// Pull Requests, Actions) with the same services as the synchronization.
	processor.SetApplier(handler)

	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			runContext, stop := context.WithCancel(context.Background()) //nolint:gosec // Fx stops the processor.
			cancel = stop
			done = make(chan struct{})

			go func() {
				defer close(done)

				ticker := time.NewTicker(time.Second)
				defer ticker.Stop()

				for {
					select {
					case <-runContext.Done():
						return
					case <-ticker.C:
						_ = processor.ProcessPending(runContext)
					}
				}
			}()

			return nil
		},
		OnStop: func(context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()
			<-done

			return nil
		},
	})
}

const (
	githubReconciliationStartupDelay = 2 * time.Minute
	githubReconciliationInterval     = 30 * time.Minute
)

func RunGitHubReconciliation(
	lc fx.Lifecycle,
	handler *api.Handler,
) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			runContext, stop := context.WithCancel(context.Background()) //nolint:gosec // Fx stops the scheduler.
			cancel = stop
			done = make(chan struct{})

			go func() {
				defer close(done)

				// A first pass shortly after start catches up the deliveries
				// missed while Girdra was stopped (GitHub does not retry them),
				// then every 30 minutes covers any webhook lost on the way.
				startup := time.NewTimer(githubReconciliationStartupDelay)
				defer startup.Stop()

				ticker := time.NewTicker(githubReconciliationInterval)
				defer ticker.Stop()

				for {
					select {
					case <-runContext.Done():
						return
					case <-startup.C:
						_ = handler.ReconcileGitHub(runContext)
					case <-ticker.C:
						_ = handler.ReconcileGitHub(runContext)
					}
				}
			}()

			return nil
		},
		OnStop: func(context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()
			<-done

			return nil
		},
	})
}

// CheckAttachmentStorage stops the start when attachments go to a directory that
// cannot be written, instead of failing at the first upload.
func CheckAttachmentStorage(lc fx.Lifecycle, provider *storage.Provider, logger *zap.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error { return provider.CheckStart(logger) },
	})
}

// ConfigureMetrics connects the sources of the optional metrics. Nothing is
// installed when they are disabled.
func ConfigureMetrics(
	registry *metrics.Registry,
	h *api.Handler,
	db *platformmongo.Database,
	hub *live.Hub,
	wakeups *live.WakeupHub,
	runner *job.Runner,
	processor *github.WebhookProcessor,
) {
	if registry == nil {
		return
	}

	api.ConfigureHTTPMetrics(h, registry.HTTP())
	registry.WithQueues(db)
	registry.WithLiveConnections("events", hub.Subscribers)
	registry.WithLiveConnections("sync", wakeups.Subscribers)
	registry.ExpectJobs(runner.Kinds(), job.OutcomeSucceeded, job.OutcomeRetried, job.OutcomeDeadLetter)
	registry.ExpectWebhooks(
		github.WebhookOutcomeProcessed, github.WebhookOutcomeRetried, github.WebhookOutcomeFailed,
	)
	runner.SetObserver(registry.ObserveJob)
	processor.SetObserver(registry.ObserveWebhook)
}

var Module = fx.Options(
	fx.Provide(
		config.Load,
		logging.NewLogger,
		metrics.New,
		func() domain.Clock { return domain.UTCClock{} },
		settings.NewService,
		securityaudit.NewService,
		account.NewService,
		auth.NewBuilder,
		NewRuntimeController,
		auth.NewManagerWithSecurity,
		NewSetupService,
		option.NewService,

		NewConnectorService,
		github.NewIssueLinkService,
		github.NewPullRequestLinkService,
		github.NewWebhookProcessor,
		recurrence.NewService,
		itemcompletion.New,
		NewWorkflowTools,
		workflow.NewService,
		recurrence.NewScheduler,
		NewStatusAgeScheduler,
		NewRecurrenceTaskExecutor,
		NewResolvedProductivityService,
		productivity.NewConfigurationService,
		NewResolvedOrganizationService,
		starter.NewService,
		fx.Annotate(
			NewAttachmentOwnerReader,
			fx.As(new(attachment.OwnerReader)),
		),
		fx.Annotate(
			storage.NewProvider,
			fx.As(fx.Self()),
			fx.As(new(document.StoreProvider)),
		),
		func(cfg config.Config) *disk.BlobStore { return disk.New(cfg.FilesDir) },
		attachment.NewService,
		notification.NewServiceWithPush,
		apps.NewService,
		func(
			repository portal.Repository,
			hosts portal.HostRepository,
			catalog *productivity.OrganizationService,
		) *portal.Service {
			return portal.NewService(repository, hosts, catalog)
		},
		visitor.NewService,
		func(cfg config.Config, repository selfupdate.Repository) *selfupdate.Service {
			return selfupdate.NewService(selfupdate.Options{
				Enabled: cfg.UpdatesEnabled, AgentToken: cfg.UpdatesAgentToken, CurrentVersion: cfg.Version,
			}, repository)
		},
		household.NewSMTPInvitationMailer,
		fx.Annotate(household.AsInvitationMailer, fx.As(new(household.InvitationMailer))),
		fx.Annotate(
			func(repository auth.RefreshTokenRepository) household.SessionRevoker { return repository },
		),
		household.NewService,
		func(
			repository access.Repository,
			members *household.Service,
			organization *productivity.OrganizationService,
			views *productivity.Service,
		) *access.Service {
			return access.NewService(repository, members, organization).WithViews(views)
		},
		calendar.NewService,
		fx.Annotate(
			push.NewServiceWithSender,
			fx.As(new(notification.PushSender)),
			fx.As(fx.Self()),
		),
		job.NewRunner,
		migrationalert.NewService,
		NewLiveHub,
		NewLiveChangeStreamInvalidator,
		NewSyncWakeupHub,
		NewSyncEventStreamer,
		fx.Annotate(
			migrationalert.AsFailureNotifier,
			fx.As(new(platformmigrations.FailureNotifier)),
		),
		fx.Annotate(platformwebpush.NewSender, fx.As(new(push.Sender))),
		mcpauth.NewRuntimeService,
		oidcclient.NewService,
		platformoauth.NewOIDCIdentityResolver,
		platformoauth.NewOIDCProviderService,
		platformoauth.NewHandler,
		platformmcp.NewCutoverRuntime,
		api.NewHandler,
		NewSyncSnapshotRefresher,
		fx.Annotate(api.NewFullRouter, fx.As(new(http.Handler))),
		NewHTTPServer,
	),
	platformmongo.Module,
	fx.WithLogger(
		func(logger *zap.Logger) fxevent.Logger { return &fxevent.ZapLogger{Logger: logger} },
	),
	fx.Invoke(
		ConfigureProductivityMCP,
		ConfigureProductivityConfigurationMCP,
		ConfigureOrganizationMCP,
		ConfigureSharedToolsMCP,
		ConfigureRecurrenceMCP,
		ConfigureItemCompletionMCP,
		ConfigureProductivityHTTP,
		api.ConfigureConnectorHTTP,
		ConfigureProductivityConfigurationHTTP,
		ConfigureOrganizationHTTP,
		ConfigureGlobalSearchHTTP,
		ConfigureSyncJournalHTTP,
		api.ConfigureSyncSnapshot,
		api.ConfigureSyncEventStream,
		api.ConfigureGitHubEvents,
		api.ConfigureGitHubIssueLinks,
		api.ConfigureGitHubPullRequestLinks,
		api.ConfigureGitHubPullRequests,
		api.ConfigureGitHubSyncErrors,
		api.ConfigureGitHubActions,
		api.ConfigureApps,
		api.ConfigureSelfUpdate,
		api.ConfigurePortal,
		ConfigurePortalRequests,
		api.ConfigureVisitors,
		api.ConfigureHousehold,
		api.ConfigureOIDCApplications,
		func(applications *oidcclient.Service, members *household.Service) {
			applications.WithRoleUsageReader(members)
		},
		api.ConfigureAccess,
		api.ConfigureStarter,
		func(
			h *api.Handler,
			organization *productivity.OrganizationService,
			members *household.Service,
			sharing *access.Service,
			inbox *notification.Service,
		) {
			service := assignment.NewService(members, sharing, organization, inbox)
			organization.WithAssignees(service)
			organization.WithMentions(service)
			api.ConfigureAssignment(h, service)
		},
		func(h *api.Handler, accounts *account.Service, builder *auth.Builder) {
			api.ConfigureSignIn(h, accounts, builder.CheckIssuer)
		},
		func(members *household.Service, accounts *account.Service) {
			members.WithPasswordLinks(accounts)
		},
		func(authn *auth.Manager, accounts *account.Service, mailer *household.SMTPInvitationMailer) {
			authn.SetAccounts(accounts, mailer)
		},
		func(authn *auth.Manager, members *household.Service) { authn.SetMemberDirectory(members) },
		func(authn *auth.Manager, repository auth.PasskeyRepository) {
			authn.SetPasskeyRepository(repository)
		},
		func(members *household.Service, provider *oidcprovider.Service) {
			members.WithApplicationSessions(provider)
		},
		func(
			authn *auth.Manager,
			provider *oidcprovider.Service,
			applications *oidcclient.Service,
		) {
			authn.SetOIDCSessionDirectory(
				platformoauth.NewOIDCAccountSessions(provider, applications),
			)
		},
		api.ConfigureCalendar,
		ConfigureItemCompletionHTTP,
		ConfigureWorkflowHTTP,
		ConfigureToolsHTTP,
		ConfigureRecurrenceHTTP,
		func(scheduler *recurrence.Scheduler, executor recurrence.Executor) {
			scheduler.WithExecutor(executor)
		},
		RegisterDependencyJobs,
		func(controller *settings.Controller, provider *storage.Provider) {
			controller.WithChangeCheck(provider.CheckChange)
		},
		(*settings.Controller).Run,
		OpenSetup,
		CheckAttachmentStorage,
		func(h *api.Handler, store *disk.BlobStore) { api.ConfigureLocalStorage(h, store) },
		(*recurrence.Scheduler).Run,
		(*StatusAgeScheduler).Run,
		(*job.Runner).Run,
		RunLiveChangeStream,
		RunSyncEventStreamer,
		RunGitHubWebhookProcessor,
		RunGitHubReconciliation,
		migrationalert.Register,
		func(h *api.Handler, db *platformmongo.Database) { api.ConfigureReadiness(h, db) },
		ConfigureMetrics,
		metrics.Run,
		RunHTTP,
	),
)
