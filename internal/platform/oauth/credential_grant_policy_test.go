package oauth

import (
	"context"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/credentialgrant"
	"go.girdra.dev/girdra/internal/oidcclient"
)

func TestCredentialGrantPolicyReaderMapsPersistedClientPolicy(t *testing.T) {
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Version: 7,
		CredentialGrantPolicy: oidcclient.CredentialGrantPolicy{
			MaxTTLSeconds: 1800, RevocationVersion: 3,
			AllowedRPIDs:   []string{"chores.example"},
			AllowedClaims:  []string{"roles", "apps"},
			AllowedScopes:  []string{"openid", "apps"},
			AllowedActions: []string{"credential.bind"},
		},
	}
	handler := &Handler{applications: oidcclient.NewService(oidcApplicationAccessRegistry{client: client})}

	policy, err := handler.CredentialGrantPolicy(context.Background(), "chores")
	if err != nil || policy.MaxTTL != 1800*time.Second || policy.Version != 7 ||
		policy.RevocationVersion != 3 || len(policy.AllowedRPIDs) != 1 ||
		len(policy.AllowedClaims) != 2 || len(policy.AllowedScopes) != 2 ||
		len(policy.AllowedActions) != 1 {
		t.Fatalf("policy snapshot = %+v, error %v", policy, err)
	}

	// #nosec G101 -- fixture values are public grant metadata, not secrets.
	pending := credentialgrant.Request{
		ClientKey: "chores", Subject: "member-01",
		RequestedTTLSeconds: 900, AllowedTTLSeconds: 900,
		RequestedClaims:      []string{"apps", "roles"},
		RequestedScopes:      []string{"openid", "apps"},
		RequestedActions:     []string{"credential.bind"},
		CredentialID:         "credential-id",
		CredentialThumbprint: "thumbprint",
		RPID:                 "chores.example",
	}

	request := credentialGrantRequestFromPending(pending)
	if request.ClientKey != pending.ClientKey || request.Subject != pending.Subject ||
		request.RequestedTTL != 900*time.Second || request.CredentialID != pending.CredentialID ||
		request.CredentialThumbprint != pending.CredentialThumbprint || request.RPID != pending.RPID {
		t.Fatalf("handoff DTO = %+v", request)
	}
}

func TestCredentialGrantPolicyReaderRejectsUnknownDisabledAndUnconfiguredClients(t *testing.T) {
	now := time.Now().UTC()
	archived := oidcclient.Client{
		ID: "app:archived", Key: "archived", Version: 2,
		ArchivedAt: &now,
	}

	unconfigured := oidcclient.Client{
		ID: "app:unconfigured", Key: "unconfigured", Version: 1,
		CredentialGrantPolicy: oidcclient.CredentialGrantPolicy{AllowedRPIDs: []string{"app.example"}},
	}
	for _, client := range []oidcclient.Client{archived, unconfigured} {
		handler := &Handler{applications: oidcclient.NewService(oidcApplicationAccessRegistry{client: client})}
		if _, err := handler.CredentialGrantPolicy(context.Background(), client.Key); err == nil {
			t.Errorf("policy reader accepted client %q", client.Key)
		}
	}

	handler := &Handler{applications: oidcclient.NewService(oidcApplicationAccessRegistry{
		client: oidcclient.Client{ID: "app:known", Key: "known", Version: 1},
	})}
	if _, err := handler.CredentialGrantPolicy(context.Background(), "unknown"); err == nil {
		t.Fatal("policy reader accepted unknown client")
	}
}
