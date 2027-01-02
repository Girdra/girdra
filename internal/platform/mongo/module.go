package mongo

import (
	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/apps"
	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/credentialgrant"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/selfupdate"
	"go.girdra.dev/girdra/internal/visitor"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/mailqueue"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/option"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/push"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
	"go.girdra.dev/girdra/internal/starter"
	"go.girdra.dev/girdra/internal/workflow"
	"go.girdra.dev/girdra/internal/workflowtools"
	"go.uber.org/fx"
)

var Module = fx.Module("mongo", fx.Provide(
	NewDatabase,
	NewMigrationRunner,
	NewSyncJournal,
	fx.Annotate(
		NewOptionRepository,
		fx.As(new(option.Repository)),
	),
	fx.Annotate(
		NewAttachmentRepository,
		fx.As(new(attachment.Repository)),
		fx.As(new(attachment.KeySampler)),
	),
	fx.Annotate(NewRecurrenceRuleRepository, fx.As(new(recurrence.RuleRepository))),
	fx.Annotate(NewRecurrenceOccurrenceRepository, fx.As(new(recurrence.OccurrenceRepository))),
	fx.Annotate(NewWorkflowRepository, fx.As(new(workflow.Repository))),
	fx.Annotate(NewWorkflowToolResultStore, fx.As(new(workflowtools.ResultStore))),
	fx.Annotate(
		NewProductivityRepository,
		fx.As(fx.Self()),
		fx.As(new(productivity.SavedViewRepository)),
		fx.As(new(productivity.FollowUpListRepository)),
		fx.As(new(productivity.OrganizationRepository)),
		fx.As(new(productivity.ProductivityConfigurationRepository)),
	),
	fx.Annotate(NewGenericProductivitySourceResolver, fx.As(new(productivity.SourceResolver))),

	fx.Annotate(NewSettingsRepository, fx.As(new(settings.Repository))),
	fx.Annotate(NewSetupRepository, fx.As(new(setup.Repository))),
	fx.Annotate(NewConnectorRepository, fx.As(new(connector.Repository))),
	fx.Annotate(
		NewGitHubWebhookRepository,
		fx.As(new(github.EventRepository)),
		fx.As(new(github.ProcessingEventRepository)),
	),
	fx.Annotate(NewGitHubIssueLinkRepository, fx.As(new(github.IssueLinkRepository))),
	fx.Annotate(NewGitHubPullRequestLinkRepository, fx.As(new(github.PullRequestLinkRepository))),
	fx.Annotate(NewGitHubPullRequestProjectionRepository, fx.As(new(github.PullRequestRepository))),
	fx.Annotate(NewGitHubSyncErrorRepository, fx.As(new(github.SyncErrorRepository))),
	fx.Annotate(NewGitHubActionsRepository, fx.As(new(github.ActionStore))),
	fx.Annotate(NewOAuthRepository, fx.As(new(mcpauth.Repository))),
	fx.Annotate(NewOIDCClientRepository, fx.As(new(oidcclient.Repository))),
	fx.Annotate(NewOIDCCredentialGrantRepository, fx.As(new(credentialgrant.Repository))),
	fx.Annotate(NewOIDCSigningKeyStore, fx.As(new(oidcprovider.SigningKeyStore))),
	fx.Annotate(NewOIDCProviderRepository, fx.As(new(oidcprovider.Repository))),
	fx.Annotate(NewSecurityAuditRepository, fx.As(new(securityaudit.Repository))),
	fx.Annotate(
		NewRefreshTokenRepository,
		fx.As(new(auth.RefreshTokenRepository)),
	),
	fx.Annotate(NewPasskeyRepository, fx.As(new(auth.PasskeyRepository))),
	fx.Annotate(NewNotificationRepository, fx.As(new(notification.Repository))),
	fx.Annotate(NewAppPreferencesRepository, fx.As(new(apps.Repository))),
	fx.Annotate(NewSelfUpdateRepository, fx.As(new(selfupdate.Repository))),
	fx.Annotate(NewPortalPublicationRepository, fx.As(new(portal.Repository))),
	fx.Annotate(NewPortalHostRepository, fx.As(new(portal.HostRepository))),
	fx.Annotate(NewPortalRequestRepository, fx.As(new(portal.RequestRepository))),
	fx.Annotate(NewPortalEngagementRepository, fx.As(new(portal.EngagementStore))),
	fx.Annotate(NewPortalVisitorRepository, fx.As(new(visitor.Repository))),
	fx.Annotate(NewAccountRepository, fx.As(new(account.Repository))),
	fx.Annotate(NewHouseholdMemberRepository, fx.As(new(household.Repository))),
	fx.Annotate(NewAccessGrantRepository, fx.As(new(access.Repository))),
	fx.Annotate(NewStarterRepository, fx.As(new(starter.Repository))),
	fx.Annotate(NewCalendarFeedRepository, fx.As(new(calendar.Repository))),
	fx.Annotate(NewPushSubscriptionRepository, fx.As(new(push.Repository))),
	fx.Annotate(NewJobRepository, fx.As(new(job.Repository))),
	fx.Annotate(NewMailRepository, fx.As(new(mailqueue.Repository))),
), fx.Invoke(RunMigrations))
