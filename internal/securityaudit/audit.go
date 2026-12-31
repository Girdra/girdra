package securityaudit

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"
)

type Event struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"-"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource"`
	Outcome   string    `json:"outcome"`
	CreatedAt time.Time `json:"createdAt"`
}

type Filter struct {
	Action string
	From   *time.Time
	To     *time.Time
	Limit  int
}

type Repository interface {
	Create(context.Context, Event) error
	List(context.Context, string, Filter) ([]Event, error)
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Record(ctx context.Context, owner, actor, action, resource, outcome string) error {
	if s.repository == nil {
		return errors.New("security audit repository is not configured")
	}

	event := Event{
		ID: uuid.NewV7().String(), OwnerID: strings.ToLower(strings.TrimSpace(owner)),
		Actor: bounded(actor, 200), Action: bounded(action, 80),
		Resource: bounded(resource, 200), Outcome: bounded(outcome, 32),
		CreatedAt: s.now().UTC(),
	}
	if event.OwnerID == "" || event.Actor == "" || event.Action == "" || event.Outcome == "" {
		return errors.New("security audit event is incomplete")
	}

	return s.repository.Create(ctx, event)
}

func (s *Service) List(ctx context.Context, owner string, filter Filter) ([]Event, error) {
	if s.repository == nil {
		return nil, errors.New("security audit repository is not configured")
	}

	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 50
	}

	filter.Action = strings.TrimSpace(filter.Action)
	if filter.Action != "" && !allowedAction(filter.Action) {
		return nil, errors.New("unsupported audit action")
	}

	return s.repository.List(ctx, strings.ToLower(strings.TrimSpace(owner)), filter)
}

func allowedAction(action string) bool {
	switch action {
	case "instance.setup", "settings.update", "data.export", "data.delete", "mcp.write", "mcp.client.revoke",
		"session.revoke", "account.login.new_device",
		"account.password.login", "account.password.change", "account.password.recovery",
		"account.password.link", "account.password.recovery_command", "household.password_link.create",
		"oidc.application.create", "oidc.application.update", "oidc.application.disable",
		"household.member.apps.update", "household.application.grant", "household.application.revoke",
		"oidc.authorization", "oidc.token.issue", "oidc.token.revoke":
		return true
	default:
		return false
	}
}

func bounded(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) > max {
		return value[:max]
	}

	return value
}
