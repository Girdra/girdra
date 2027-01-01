package oauth

import (
	"context"
	"errors"
	"strings"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/settings"
)

type OIDCIdentityResolver struct {
	members      *household.Service
	applications *oidcclient.Service
	runtime      *settings.Controller
}

func NewOIDCIdentityResolver(
	members *household.Service,
	applications *oidcclient.Service,
	runtime *settings.Controller,
) *OIDCIdentityResolver {
	return &OIDCIdentityResolver{members: members, applications: applications, runtime: runtime}
}

func (r *OIDCIdentityResolver) ResolveOIDCIdentity(
	ctx context.Context,
	email string,
) (oidcprovider.Identity, error) {
	snapshot := r.runtime.Current()
	if snapshot == nil || snapshot.State.SetupRequired {
		return oidcprovider.Identity{}, errors.New("OIDC identity directory unavailable")
	}

	email = strings.ToLower(strings.TrimSpace(email))

	ownerEmail := strings.ToLower(strings.TrimSpace(snapshot.State.Settings.AllowedGoogleEmail))
	if snapshot.State.Settings.AuthDisabled {
		ownerEmail = oidcDevelopmentEmail
	}

	if email == "" || ownerEmail == "" {
		return oidcprovider.Identity{}, errors.New("OIDC identity unavailable")
	}

	if email == ownerEmail {
		apps, err := r.applications.List(ctx)
		if err != nil {
			return oidcprovider.Identity{}, err
		}

		keys := make([]string, 0, len(apps))
		for _, application := range apps {
			if application.ArchivedAt == nil {
				keys = append(keys, application.Key)
			}
		}

		return oidcprovider.Identity{
			Subject: "owner:" + ownerEmail, Email: ownerEmail,
			Role: actor.RoleOwner, Apps: keys,
		}, nil
	}

	if r.members == nil {
		return oidcprovider.Identity{}, actor.ErrNotInvited
	}

	person, err := r.members.Lookup(ctx, ownerEmail, email)
	if err != nil {
		return oidcprovider.Identity{}, err
	}

	if person.Role == actor.RoleOwner || person.MemberID == "" {
		return oidcprovider.Identity{}, actor.ErrNotInvited
	}

	applications, err := r.applications.List(ctx)
	if err != nil {
		return oidcprovider.Identity{}, err
	}

	active := make(map[string]bool, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			active[application.Key] = true
		}
	}

	authorizedApps := make([]string, 0, len(person.Apps))
	for _, key := range person.Apps {
		if active[key] {
			authorizedApps = append(authorizedApps, key)
		}
	}

	return oidcprovider.Identity{
		Subject: person.MemberID, Email: person.Email, Name: person.Name,
		Role: person.Role, Apps: authorizedApps,
		ApplicationRoleOverrides: person.ApplicationRoleOverrides,
	}, nil
}

func (r *OIDCIdentityResolver) Ready(ctx context.Context) error {
	snapshot := r.runtime.Current()
	if snapshot == nil || snapshot.State.SetupRequired {
		return errors.New("OIDC identity directory unavailable")
	}

	ownerEmail := strings.ToLower(strings.TrimSpace(snapshot.State.Settings.AllowedGoogleEmail))
	if snapshot.State.Settings.AuthDisabled {
		ownerEmail = oidcDevelopmentEmail
	}

	_, err := r.ResolveOIDCIdentity(ctx, ownerEmail)

	return err
}

func NewOIDCProviderService(
	repository oidcprovider.Repository,
	signingKeys oidcprovider.SigningKeyStore,
	applications *oidcclient.Service,
	identities *OIDCIdentityResolver,
	runtime *settings.Controller,
) *oidcprovider.Service {
	return oidcprovider.NewService(
		repository,
		applications,
		identities,
		oidcprovider.NewSigningKeyManager(signingKeys),
	).WithIssuer(func() string {
		snapshot := runtime.Current()
		if snapshot == nil {
			return ""
		}

		domain := strings.TrimSpace(snapshot.State.Settings.AppDomain)
		if domain == "" {
			return ""
		}

		return "https://" + domain
	})
}
