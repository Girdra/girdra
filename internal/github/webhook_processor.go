package github

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

type ConnectorReader interface {
	Get(context.Context, string, string) (connector.Connector, error)
}

// WebhookProcessor turns the durable webhook inbox into local GitHub relations.
// Status transitions are applied by the Actions projection after successful runs.
type WebhookProcessor struct {
	events     ProcessingEventRepository
	connectors ConnectorReader
	issues     *IssueLinkService
	pulls      *PullRequestLinkService
	applier    WebhookApplier
	clock      func() time.Time
	lease      time.Duration
	observer   func(outcome string)
}

// Outcomes of one attempt, given to the observer.
const (
	WebhookOutcomeProcessed = "processed"
	WebhookOutcomeRetried   = "retried"
	WebhookOutcomeFailed    = "failed"
)

// SetObserver is called once at start, to follow the outcome of each attempt.
func (p *WebhookProcessor) SetObserver(observer func(outcome string)) { p.observer = observer }

func (p *WebhookProcessor) observe(outcome string) {
	if p.observer != nil {
		p.observer(outcome)
	}
}

// WebhookApplier projects a delivery into the local read models (Issues
// cards, Pull Requests, Actions runs and jobs, checks). It must be idempotent:
// a failed delivery is retried and the reconciliation replays the same data.
type WebhookApplier interface {
	ApplyGitHubWebhook(ctx context.Context, event WebhookEvent) error
}

// SetApplier plugs the projection of the deliveries; it is set once at start.
func (p *WebhookProcessor) SetApplier(applier WebhookApplier) {
	p.applier = applier
}

// webhookBatch bounds the deliveries handled per tick: a run sends several
// workflow_job and check_run deliveries per job, one per second would lag.
const webhookBatch = 100

// ProcessPending drains the inbox, up to webhookBatch deliveries.
func (p *WebhookProcessor) ProcessPending(ctx context.Context) error {
	var failures []error

	for range webhookBatch {
		if ctx.Err() != nil {
			break
		}

		claimed, err := p.processNext(ctx)
		if err != nil {
			failures = append(failures, err)
		}

		if !claimed {
			break
		}
	}

	return errors.Join(failures...)
}

func NewWebhookProcessor(
	events ProcessingEventRepository,
	connectors *connector.Service,
	issues *IssueLinkService,
	pulls *PullRequestLinkService,
) *WebhookProcessor {
	return &WebhookProcessor{
		events: events, connectors: connectors, issues: issues, pulls: pulls,
		clock: func() time.Time { return time.Now().UTC() },
		lease: 5 * time.Minute,
	}
}

func (p *WebhookProcessor) ProcessOne(ctx context.Context) error {
	_, err := p.processNext(ctx)

	return err
}

func (p *WebhookProcessor) processNext(ctx context.Context) (bool, error) {
	if p.events == nil {
		return false, errors.New("GitHub webhook repository is not configured")
	}

	now := p.clock().UTC()

	event, err := p.events.ClaimPending(ctx, now, p.lease)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil
		}

		return false, err
	}

	return true, p.handle(ctx, event, now)
}

func (p *WebhookProcessor) handle(ctx context.Context, event WebhookEvent, now time.Time) error {
	if err := p.process(ctx, event); err != nil {
		if event.Attempts >= 5 {
			if permanent, ok := p.events.(PermanentFailureEventRepository); ok {
				p.observe(WebhookOutcomeFailed)

				_ = permanent.MarkPermanentlyFailed(ctx, event.DeliveryID, message.DetailOf(err), now)

				return err
			}
		}

		p.observe(WebhookOutcomeRetried)

		next := now.Add(time.Duration(max(event.Attempts, 1)) * time.Minute)
		_ = p.events.MarkFailed(ctx, event.DeliveryID, message.DetailOf(err), next)

		return err
	}

	p.observe(WebhookOutcomeProcessed)

	return p.events.MarkProcessed(ctx, event.DeliveryID, p.clock().UTC())
}

func (p *WebhookProcessor) process(ctx context.Context, event WebhookEvent) error {
	if event.Event == "pull_request" {
		if err := p.processPullRequestLinks(ctx, event); err != nil {
			return err
		}
	}

	if p.applier == nil {
		return nil
	}

	return p.applier.ApplyGitHubWebhook(ctx, event)
}

//nolint:gocognit // The processor makes signature, relation and trigger ordering explicit.
func (p *WebhookProcessor) processPullRequestLinks(ctx context.Context, event WebhookEvent) error {
	if p.connectors == nil || p.issues == nil || p.pulls == nil {
		return errors.New("GitHub webhook processor is not configured")
	}

	value, err := DecodePullRequestEvent(event.Payload)
	if err != nil {
		return err
	}

	references := IssueReferences(value.PullRequest.Title, value.PullRequest.Body)
	if len(references) == 0 {
		return nil
	}

	for _, connectorID := range event.ConnectorIDs {
		connection, err := p.connectors.Get(ctx, event.OwnerID, connectorID)
		if err != nil || connection.Status != connector.StatusActive ||
			connection.ArchivedAt != nil || !connection.AllowsRepository(event.Repository) {
			continue
		}

		for _, reference := range references {
			if !sameRepository(reference, event.Repository) {
				continue
			}

			issue, err := p.issues.GetByIssue(ctx, event.OwnerID, event.Repository, reference.Number)
			if err != nil {
				if errors.Is(err, ErrIssueLinkNotFound) {
					continue
				}

				return err
			}

			link := NewPullRequestLink(
				event.OwnerID,
				issue.WorkspaceID,
				connection.ID,
				event.Repository,
				value.PullRequest.Number,
				value.PullRequest.NodeID,
				value.PullRequest.Title,
				value.PullRequest.HTMLURL,
				value.PullRequest.State,
				value.PullRequest.Merged,
				issue.ID,
				p.clock().UTC(),
			)
			if err := p.pulls.Create(ctx, link); err != nil &&
				!errors.Is(err, ErrPullRequestLinkConflict) {
				// Mongo's duplicate-key error is intentionally treated as an
				// idempotent replay by the processor.
				if !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
					return err
				}
			}
		}
	}

	return nil
}

func sameRepository(reference IssueReference, repository string) bool {
	if reference.Owner == "" || reference.Repo == "" {
		return true
	}

	return strings.EqualFold(reference.Owner+"/"+reference.Repo, repository)
}

func max(left, right int) int {
	if left > right {
		return left
	}

	return right
}
