package api

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/push"
)

type subscriptionCreateInput struct {
	Body struct {
		Channel        string     `json:"channel"`
		Endpoint       string     `json:"endpoint"`
		ExpirationTime *time.Time `json:"expirationTime,omitempty"`
		UserAgent      string     `json:"userAgent,omitempty"`
		Keys           struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
}
type subscriptionIDInput struct {
	ID string `path:"id"`
}
type subscriptionBody struct {
	ID             string     `json:"id"`
	Channel        string     `json:"channel"`
	Endpoint       string     `json:"endpoint"`
	ExpirationTime *time.Time `json:"expirationTime,omitempty"`
	UserAgent      string     `json:"userAgent,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastSeenAt     time.Time  `json:"lastSeenAt"`
}
type subscriptionListOutput struct{ Body []subscriptionBody }

type webPushConfigurationOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"publicKey"`
	}
}

func (h *Handler) getWebPushConfiguration(
	context.Context,
	*struct{},
) (*webPushConfigurationOutput, error) {
	snapshot := h.settings.Current()
	if snapshot == nil {
		return nil, domain.ErrNotFound
	}

	out := &webPushConfigurationOutput{CacheControl: cacheControlNoStore}
	out.Body.Enabled = snapshot.State.Settings.WebPushEnabled
	out.Body.PublicKey = snapshot.State.Settings.WebPushPublicKey

	return out, nil
}

func subscriptionBodyOf(value push.Subscription) subscriptionBody {
	return subscriptionBody{
		ID:             value.ID,
		Channel:        value.Channel,
		Endpoint:       value.Endpoint,
		ExpirationTime: value.ExpirationTime,
		UserAgent:      value.UserAgent,
		CreatedAt:      value.CreatedAt.UTC(),
		LastSeenAt:     value.LastSeenAt.UTC(),
	}
}

func (h *Handler) createNotificationSubscription(
	ctx context.Context,
	input *subscriptionCreateInput,
) (*subscriptionBody, error) {
	user, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	value, err := h.subscriptions.Upsert(
		ctx,
		user,
		push.Input{
			Channel:        input.Body.Channel,
			Endpoint:       input.Body.Endpoint,
			P256DH:         input.Body.Keys.P256DH,
			Auth:           input.Body.Keys.Auth,
			ExpirationTime: input.Body.ExpirationTime,
			UserAgent:      input.Body.UserAgent,
		},
	)
	if err != nil {
		return nil, err
	}

	body := subscriptionBodyOf(value)

	return &body, nil
}

func (h *Handler) listNotificationSubscriptions(
	ctx context.Context,
	_ *struct{},
) (*subscriptionListOutput, error) {
	user, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	values, err := h.subscriptions.List(ctx, user)
	if err != nil {
		return nil, err
	}

	body := make([]subscriptionBody, 0, len(values))
	for _, value := range values {
		body = append(body, subscriptionBodyOf(value))
	}

	return &subscriptionListOutput{Body: body}, nil
}

func (h *Handler) revokeNotificationSubscription(
	ctx context.Context,
	input *subscriptionIDInput,
) (*struct{}, error) {
	user, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	if err := h.subscriptions.Revoke(ctx, user, input.ID); err != nil {
		return nil, err
	}

	return &struct{}{}, nil
}
