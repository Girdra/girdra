package oauth

import (
	"context"
	"slices"
	"time"

	"go.girdra.dev/girdra/internal/credentialgrant"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

// CredentialGrantPolicy adapts the OIDC client registry's persisted
// per-application policy to the issuer contract. It deliberately does not
// infer RP IDs from callback URLs.
func (h *Handler) CredentialGrantPolicy(
	ctx context.Context,
	key string,
) (oidcprovider.CredentialGrantPolicy, error) {
	if h.applications == nil || key == "" {
		return oidcprovider.CredentialGrantPolicy{}, oidcprovider.ErrInvalidCredentialGrant
	}

	client, err := h.applications.Get(ctx, key)
	if err != nil || client.ArchivedAt != nil || client.Key != key ||
		client.ID != "app:"+key || client.Version == 0 {
		return oidcprovider.CredentialGrantPolicy{}, oidcprovider.ErrInvalidCredentialGrant
	}

	stored := client.CredentialGrantPolicy
	if stored.MaxTTLSeconds <= 0 || len(stored.AllowedRPIDs) == 0 ||
		len(stored.AllowedClaims)+len(stored.AllowedScopes) == 0 ||
		!slices.Contains(stored.AllowedActions, "credential.bind") {
		return oidcprovider.CredentialGrantPolicy{}, oidcprovider.ErrInvalidCredentialGrant
	}

	return oidcprovider.CredentialGrantPolicy{
		MaxTTL:            time.Duration(stored.MaxTTLSeconds) * time.Second,
		Version:           client.Version,
		RevocationVersion: stored.RevocationVersion,
		AllowedRPIDs:      append([]string{}, stored.AllowedRPIDs...),
		AllowedClaims:     append([]string{}, stored.AllowedClaims...),
		AllowedScopes:     append([]string{}, stored.AllowedScopes...),
		AllowedActions:    append([]string{}, stored.AllowedActions...),
	}, nil
}

// credentialGrantRequestFromPending is the one-way adapter from the
// user-confirmed handoff to the stable request DTO of the issuer.
func credentialGrantRequestFromPending(
	pending credentialgrant.Request,
) oidcprovider.CredentialGrantRequest {
	return oidcprovider.CredentialGrantRequest{
		ClientKey:            pending.ClientKey,
		PolicyVersion:        pending.PolicyVersion,
		Subject:              pending.Subject,
		RequestedTTL:         time.Duration(pending.AllowedTTLSeconds) * time.Second,
		Claims:               append([]string{}, pending.RequestedClaims...),
		Scopes:               append([]string{}, pending.RequestedScopes...),
		Actions:              append([]string{}, pending.RequestedActions...),
		CredentialID:         pending.CredentialID,
		CredentialThumbprint: pending.CredentialThumbprint,
		RPID:                 pending.RPID,
	}
}

var _ oidcprovider.CredentialGrantPolicyReader = (*Handler)(nil)
