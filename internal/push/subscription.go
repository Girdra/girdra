package push

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

type Subscription struct {
	ID             string
	UserID         string
	Channel        string
	Endpoint       string
	P256DH         string
	Auth           string
	ExpirationTime *time.Time
	UserAgent      string
	CreatedAt      time.Time
	LastSeenAt     time.Time
	RevokedAt      *time.Time
}

type Input struct {
	Channel        string
	Endpoint       string
	P256DH         string
	Auth           string
	ExpirationTime *time.Time
	UserAgent      string
}

func (s Subscription) Validate() error {
	parsed, err := url.Parse(s.Endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" ||
		len(s.Endpoint) > 4096 {
		return message.PushEndpointInvalid.As(domain.ErrInvalid)
	}

	if s.Channel != "web_push" {
		return fmt.Errorf("%w: unsupported push channel", domain.ErrInvalid)
	}

	for name, value := range map[string]string{"p256dh": s.P256DH, "auth": s.Auth} {
		decoded, decodeErr := base64.RawURLEncoding.DecodeString(value)
		if decodeErr != nil || len(decoded) == 0 || len(decoded) > 256 {
			return fmt.Errorf("%w: invalid %s key", domain.ErrInvalid, name)
		}
	}

	return nil
}

type Sender interface {
	Send(context.Context, Subscription, string, string, string, string) error
}

type Repository interface {
	Upsert(context.Context, Subscription) error
	List(context.Context, string) ([]Subscription, error)
	Revoke(context.Context, string, string, time.Time) error
}

type Service struct {
	repository Repository
	clock      domain.Clock
	sender     Sender
}

func NewService(
	repository Repository,
	clock domain.Clock,
) *Service {
	return &Service{repository: repository, clock: clock}
}

func NewServiceWithSender(
	repository Repository,
	clock domain.Clock,
	sender Sender,
) *Service {
	return &Service{
		repository: repository,
		clock:      clock,
		sender:     sender,
	}
}

func (s *Service) Upsert(
	ctx context.Context,
	userID string,
	input Input,
) (Subscription, error) {
	id := uuid.NewV7().String()

	now := s.clock.Now().UTC()

	value := Subscription{
		ID:             id,
		UserID:         strings.ToLower(strings.TrimSpace(userID)),
		Channel:        input.Channel,
		Endpoint:       strings.TrimSpace(input.Endpoint),
		P256DH:         strings.TrimSpace(input.P256DH),
		Auth:           strings.TrimSpace(input.Auth),
		ExpirationTime: input.ExpirationTime,
		UserAgent:      truncate(input.UserAgent, 512),
		CreatedAt:      now,
		LastSeenAt:     now,
	}
	if err := value.Validate(); err != nil {
		return Subscription{}, err
	}

	if err := s.repository.Upsert(ctx, value); err != nil {
		return Subscription{}, err
	}

	return value, nil
}

func (s *Service) List(
	ctx context.Context,
	userID string,
) ([]Subscription, error) {
	return s.repository.List(ctx, strings.ToLower(strings.TrimSpace(userID)))
}

func (s *Service) Revoke(ctx context.Context, userID, id string) error {
	return s.repository.Revoke(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		strings.TrimSpace(id),
		s.clock.Now().UTC(),
	)
}

func (s *Service) Send(
	ctx context.Context,
	userID, title, body, route, notificationID string,
) error {
	if s.sender == nil {
		return fmt.Errorf("push sender is not configured")
	}

	values, err := s.repository.List(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
	)
	if err != nil {
		return err
	}

	for _, value := range values {
		if err := s.sender.Send(ctx, value, title, body, route, notificationID); err != nil {
			return err
		}
	}

	return nil
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) > limit {
		return value[:limit]
	}

	return value
}
