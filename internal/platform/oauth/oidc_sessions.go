package oauth

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/platform/auth"
)

type oidcAccountSessions struct {
	provider     *oidcprovider.Service
	applications *oidcclient.Service
}

func NewOIDCAccountSessions(
	provider *oidcprovider.Service,
	applications *oidcclient.Service,
) auth.OIDCSessionDirectory {
	return &oidcAccountSessions{provider: provider, applications: applications}
}

func (s *oidcAccountSessions) ListAccountSessions(
	ctx context.Context,
	email string,
	now time.Time,
) ([]auth.ActiveSession, error) {
	values, err := s.provider.ListSessions(ctx, email, now)
	if err != nil {
		return nil, err
	}

	result := make([]auth.ActiveSession, 0, len(values))
	for _, value := range values {
		application, getErr := s.applications.Get(ctx, value.ClientKey)
		if getErr != nil {
			return nil, getErr
		}

		result = append(result, auth.ActiveSession{
			FamilyID: "oidc:" + value.ID, Device: value.Device,
			Application: application.Name, IssuedAt: value.CreatedAt,
			LastUsedAt: value.LastUsedAt,
		})
	}

	return result, nil
}

func (s *oidcAccountSessions) RevokeAccountSession(
	ctx context.Context,
	email, id string,
	now time.Time,
) error {
	return s.provider.RevokeAccountSession(ctx, email, id, now)
}
