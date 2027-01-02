package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/fx"
)

const operationTimeout = 10 * time.Second

type Database struct {
	settingsCipher *settingsCipher
	Client         *mongo.Client
	DB             *safeDatabase
	environment    string
}

func NewDatabase(lc fx.Lifecycle, cfg config.Config) (*Database, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, fmt.Errorf("connect MongoDB: %w", err)
	}

	db := &Database{
		Client:         client,
		DB:             &safeDatabase{Database: client.Database(cfg.MongoDatabase)},
		environment:    cfg.Environment,
		settingsCipher: &settingsCipher{},
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, operationTimeout)
			defer cancel()

			if err := client.Ping(ctx, nil); err != nil {
				return fmt.Errorf("ping MongoDB: %w", err)
			}

			return db.unlockSettings(ctx, cfg.SettingsKeyFile)
		},
		OnStop: func(ctx context.Context) error { return client.Disconnect(ctx) },
	})

	return db, nil
}

// withTransaction runs fn in a transaction. Inside another one, fn joins it: the
// outer transaction commits or cancels everything.
func (d *Database) withTransaction(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	return d.withTransactionTimeout(ctx, operationTimeout, fn)
}

func (d *Database) withTransactionTimeout(
	ctx context.Context,
	timeout time.Duration,
	fn func(context.Context) error,
) error {
	if mongo.SessionFromContext(ctx) != nil {
		return fn(ctx)
	}

	transactionCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	session, err := d.Client.StartSession()
	if err != nil {
		return mapError(err)
	}
	defer session.EndSession(transactionCtx)

	_, err = session.WithTransaction(
		transactionCtx,
		func(sessionCtx context.Context) (any, error) {
			return nil, fn(sessionCtx)
		},
	)

	return mapError(err)
}

func (d *Database) ensureIndexes(ctx context.Context) error {
	indexes := map[string][]mongo.IndexModel{
		accountPasswordLinksCollection: accountPasswordLinkIndexes(),
		authenticatorRecordsCollection: {
			{
				Keys:    bson.D{{Key: "credential_id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "user_email", Value: 1}, {Key: "created_at", Value: -1}},
			},
		},
		authenticatorCeremoniesCollection: {
			{
				Keys:    bson.D{{Key: "expires_at", Value: 1}},
				Options: options.Index().SetExpireAfterSeconds(0),
			},
		},
		securityAuditCollection: {
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "created_at", Value: -1},
				},
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "action", Value: 1},
					{Key: "created_at", Value: -1},
				},
			},
		},
		"oidc_revocations": {
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "sequence", Value: 1}},
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "client_key", Value: 1},
					{Key: "subject", Value: 1},
					{Key: "sequence", Value: 1},
				},
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "idempotency_key", Value: 1}},
				Options: options.Index().SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oidcRevocationEventKind}),
			},
		},
		"options": {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "type", Value: 1},
					{Key: "active", Value: 1},
					{Key: "order", Value: 1},
				},
			},
			{
				Keys: bson.D{
					{Key: "type", Value: 1},
					{Key: "label", Value: 1},
				},
				Options: options.Index().SetUnique(true),
			},
		},
		"attachments": {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "owner_type", Value: 1},
					{Key: "item_id", Value: 1},
					{Key: "archived_at", Value: 1},
				},
			},
			itemAttachmentSearchIndexes()[0],
		},
		"recurrence_rules": recurrenceRuleIndexes(),
		"workflows": {
			{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "updated_at", Value: -1},
				},
			},
		},
		"workflow_executions": {
			{
				Keys:    workflowExecutionScopeIndex().Keys,
				Options: workflowExecutionScopeIndex().Options,
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "started_at", Value: -1},
				},
			},
		},
		"workflow_tool_results":  workflowToolResultIndexes(),
		"recurrence_occurrences": recurrenceOccurrenceIndexes(),
		"organization_options": {
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "type", Value: 1}, {Key: "order", Value: 1}}},
		},
		"organization_task_types": {
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
		},
		"organization_item_templates": {
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
		},
		organizationSpacesCollection: {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "order", Value: 1},
				},
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "order", Value: 1},
					{Key: "created_at", Value: 1},
				},
			},
		},
		organizationFoldersCollection: {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "space_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "order", Value: 1},
				},
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "order", Value: 1},
					{Key: "created_at", Value: 1},
				},
			},
		},
		"productivity_dashboards": {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "created_at", Value: 1},
				},
			},
		},
		"settings": {
			{
				Keys: bson.D{{Key: "type", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"type": bson.M{"$exists": true}}),
			},
		},
		"oauth": {
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "key", Value: 1}},
				Options: options.Index().SetName("oidc_application_key_unique").SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oauthKindOIDCClient}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetName("oidc_signing_key_id_unique").SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oidcSigningKeyKind}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "hash", Value: 1}},
				Options: options.Index().SetName("oidc_code_hash_unique").SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oidcProviderCodeKind}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "session_id", Value: 1}, {Key: "revoked_at", Value: 1}},
				Options: options.Index().SetName("oidc_refresh_family").
					SetPartialFilterExpression(bson.M{"kind": oidcProviderRefreshKind}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "client_key", Value: 1},
					{Key: "email", Value: 1},
					{Key: "revoked_at", Value: 1},
				},
				Options: options.Index().SetName("oidc_refresh_app_user").
					SetPartialFilterExpression(bson.M{"kind": oidcProviderRefreshKind}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "expires_at", Value: 1}},
				Options: options.Index().SetName("oidc_refresh_expiry").
					SetPartialFilterExpression(bson.M{"kind": bson.M{"$in": bson.A{oidcProviderCodeKind, oidcProviderSessionKind, oidcProviderRefreshKind}}}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "email", Value: 1},
					{Key: "client_key", Value: 1},
					{Key: "revoked_at", Value: 1},
				},
				Options: options.Index().SetName("oidc_member_app_sessions").
					SetPartialFilterExpression(bson.M{"kind": oidcProviderSessionKind}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "email", Value: 1},
					{Key: "expires_at", Value: 1},
					{Key: "revoked_at", Value: 1},
				},
				Options: options.Index().SetName("oidc_active_sessions").
					SetPartialFilterExpression(bson.M{"kind": oidcProviderSessionKind}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oauthKindClient}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "hash", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": bson.M{"$in": bson.A{oauthKindCode, oauthKindAccessToken, oauthKindRefreshToken}}}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "token_hash", Value: 1},
				},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oauthKindAuthRefresh}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "family_id", Value: 1},
					{Key: "archived_at", Value: 1},
				},
				Options: options.Index().
					SetPartialFilterExpression(bson.M{"kind": bson.M{"$in": bson.A{oauthKindAccessToken, oauthKindRefreshToken}}}),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "family_id", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oauthKindRevokedFamily}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "subject", Value: 1},
					{Key: "client_id", Value: 1},
				},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"kind": oauthKindGrantGeneration}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "user_email", Value: 1},
					{Key: "revoked_at", Value: 1},
					{Key: "expires_at", Value: 1},
				},
				Options: options.Index().
					SetPartialFilterExpression(bson.M{"kind": oauthKindAuthRefresh}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "user_email", Value: 1},
					{Key: "device_key", Value: 1},
				},
				Options: options.Index().
					SetPartialFilterExpression(bson.M{"kind": oauthKindAuthRefresh}),
			},
			{
				Keys: bson.D{
					{Key: "kind", Value: 1},
					{Key: "expires_at", Value: 1},
				},
				Options: options.Index().
					SetPartialFilterExpression(bson.M{"kind": bson.M{"$in": bson.A{oauthKindCode, oauthKindAccessToken, oauthKindRefreshToken, oauthKindAuthRefresh}}}),
			},
		},
		oidcGrantRequestsCollection: {
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetName("credential_grant_kind_id_unique").
					SetUnique(true),
			},
			{
				Keys: bson.D{{Key: "kind", Value: 1}, {Key: "approval_code_hash", Value: 1}},
				Options: options.Index().SetName("credential_grant_approval_code_unique").
					SetUnique(true).
					SetPartialFilterExpression(bson.M{
						"kind":               credentialGrantRequestKind,
						"approval_code_hash": bson.M{"$exists": true},
					}),
			},
			{
				Keys: bson.D{{Key: "expires_at", Value: 1}},
				Options: options.Index().SetName("credential_grant_request_ttl").
					SetExpireAfterSeconds(0).
					SetPartialFilterExpression(bson.M{"kind": credentialGrantRequestKind}),
			},
		},
		"jobs": {
			{
				Keys: bson.D{
					{Key: "status", Value: 1},
					{Key: "scheduled_at", Value: 1},
					{Key: "locked_until", Value: 1},
				},
			},
			{
				Keys: bson.D{{Key: "deduplication_key", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"deduplication_key": bson.M{"$exists": true}}),
			},
		},
		"connectors": {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "updated_at", Value: -1},
				},
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "type", Value: 1},
					{Key: "provider", Value: 1},
					{Key: "archived_at", Value: 1},
				},
			},
		},
		"github_webhook_events": {
			{
				Keys:    bson.D{{Key: "delivery_id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "status", Value: 1},
					{Key: "received_at", Value: 1},
				},
			},
			{
				Keys: bson.D{
					{Key: "connector_ids", Value: 1},
					{Key: "repository", Value: 1},
					{Key: "received_at", Value: -1},
				},
				Options: options.Index().SetCollation(repositoryCollation()),
			},
		},
		"github_issue_links":            githubIssueLinkIndexes(),
		"github_pull_request_links":     githubPullRequestLinkIndexes(),
		"github_pull_requests":          githubPullRequestProjectionIndexes(),
		"github_sync_errors":            githubSyncErrorIndexes(),
		githubActionRunsCollection:      githubActionRunIndexes(),
		githubActionJobsCollection:      githubActionJobIndexes(),
		githubActionWorkflowsCollection: githubActionWorkflowIndexes(),
		githubCheckRunsCollection:       githubCheckRunIndexes(),
		"mail_queue": {
			{
				Keys: bson.D{
					{Key: "status", Value: 1},
					{Key: "scheduled_at", Value: 1},
					{Key: "locked_until", Value: 1},
				},
			},
			{
				Keys: bson.D{{Key: "deduplication_key", Value: 1}},
				Options: options.Index().
					SetUnique(true).
					SetPartialFilterExpression(bson.M{"deduplication_key": bson.M{"$exists": true}}),
			},
		},
		"notification_subscriptions": {
			{
				Keys: bson.D{
					{Key: "user_id", Value: 1},
					{Key: "channel", Value: 1},
					{Key: "endpoint", Value: 1},
				},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "user_id", Value: 1},
					{Key: "revoked_at", Value: 1},
				},
			},
		},
		"notifications": {
			{
				Keys: bson.D{
					{Key: "user_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "created_at", Value: -1},
				},
			},
			{
				Keys: bson.D{
					{Key: "user_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "archived_at", Value: 1},
					{Key: "created_at", Value: -1},
				},
			},
			{
				Keys: bson.D{
					{Key: "user_id", Value: 1},
					{Key: "read_at", Value: 1},
					{Key: "archived_at", Value: 1},
				},
			},
			{
				Keys:    bson.D{{Key: "source_event_id", Value: 1}},
				Options: options.Index().SetUnique(true).SetSparse(true),
			},
		},
		"inbox_preferences":             inboxPreferencesIndexes(),
		appPreferencesCollection:        appPreferencesIndexes(),
		portalPublicationsCollection:    portalPublicationIndexes(),
		portalHostsCollection:           portalHostIndexes(),
		portalRequestsCollection:        portalRequestIndexes(),
		portalEngagementCollection:      portalEngagementIndexes(),
		portalVisitorsCollection:        portalVisitorIndexes(),
		portalVisitorSessionsCollection: portalVisitorSessionIndexes(),
		householdMembersCollection:      householdMemberIndexes(),
		accessGrantsCollection:          accessGrantIndexes(),
		calendarFeedsCollection:         calendarFeedIndexes(),
		"organization_items":            organizationItemReadIndexes(),
		"organization_item_comments":    itemCommentReadIndexes(),
		"sync_counters": {
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
				},
				Options: options.Index().SetUnique(true),
			},
		},
		"sync_events": {
			{
				Keys:    bson.D{{Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "seq", Value: 1},
				},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys:    bson.D{{Key: "occurred_at", Value: 1}},
				Options: options.Index().SetExpireAfterSeconds(int32(syncJournalRetention.Seconds())),
			},
		},
		"sync_item_heads": {
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "workspace_id", Value: 1},
					{Key: "entity", Value: 1},
					{Key: "entity_id", Value: 1},
				},
				Options: options.Index().SetUnique(true),
			},
		},
		"organization_item_links": {
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
				Options: options.Index().SetUnique(true),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "item_id", Value: 1},
					{Key: "target_item_id", Value: 1},
					{Key: "kind", Value: 1},
				},
				Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{
					"archived_at": nil, "target_item_id": bson.M{"$type": "string"},
				}),
			},
			{
				Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "item_id", Value: 1}, {Key: "url", Value: 1}},
				Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{
					"archived_at": nil, "url": bson.M{"$type": "string"},
				}),
			},
			{
				Keys: bson.D{
					{Key: "owner_id", Value: 1},
					{Key: "target_item_id", Value: 1},
					{Key: "archived_at", Value: 1},
				},
			},
		},
		"organization_lists": organizationListReadIndexes(),
		"saved_views":        savedViewIndexes(),
		"organization_field_definitions": {
			{Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "list_id", Value: 1}, {Key: "archived_at", Value: 1}}},
		},
		"productivity_item_templates": {
			{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "workspace_id", Value: 1}, {Key: "name", Value: 1}},
				Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"archived_at": nil}),
			},
		},
		"productivity_task_types": {
			{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{
				Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "workspace_id", Value: 1}, {Key: "name", Value: 1}},
				Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"archived_at": nil}),
			},
		},
	}
	for collection, models := range indexes {
		if _, err := d.DB.Collection(collection).Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("create %s indexes: %w", collection, err)
		}
	}

	return nil
}

func mapError(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.ErrNotFound
	}

	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrConflict
	}

	return err
}

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, operationTimeout)
}
