package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"girdra.dev/girdra/internal/connector"
	platformgithub "girdra.dev/girdra/internal/platform/github"
	"github.com/danielgtaylor/huma/v2"
)

// githubAccessExpiresAtConfig mirrors the connector key in which the
// expiry of the GitHub App user token is stored (RFC 3339, empty when the
// token does not expire).
const githubAccessExpiresAtConfig = "accessExpiresAt"

// githubTokenRefreshMargin renews a token a little before GitHub rejects it,
// so a long synchronization does not start with a token about to expire.
const githubTokenRefreshMargin = 10 * time.Minute

func githubTokenExpiry(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.UTC().Format(time.RFC3339)
}

// githubAccessToken returns a usable user token for the connector. GitHub App
// user tokens expire after eight hours: the token is refreshed with the stored
// refresh token, and the rotated pair is saved on the connector.
func (h *Handler) githubAccessToken(
	ctx context.Context,
	owner string,
	connection connector.Connector,
) (connector.Connector, string, error) {
	token := strings.TrimSpace(connection.Secrets["accessToken"])
	if token == "" {
		return connection, "", huma.NewError(
			http.StatusUnprocessableEntity,
			"Le connecteur GitHub doit être autorisé avant sa configuration.",
		)
	}

	expiresAt, err := time.Parse(time.RFC3339, strings.TrimSpace(connection.Config[githubAccessExpiresAtConfig]))
	if err != nil || nowUTC().Add(githubTokenRefreshMargin).Before(expiresAt) {
		// No known expiry (classic OAuth token or connector authorized before
		// the refresh support): the token is used as is.
		return connection, token, nil
	}

	refreshToken := strings.TrimSpace(connection.Secrets["refreshToken"])
	if refreshToken == "" {
		return connection, "", githubAuthorizationExpired()
	}

	client := platformgithub.Client{
		OAuthBaseURL: h.githubOAuthBaseURL,
		ClientID:     connection.Config["clientId"],
		ClientSecret: connection.Secrets["clientSecret"],
	}

	grant, err := client.RefreshToken(ctx, refreshToken)
	if err != nil {
		return connection, "", githubAuthorizationExpired()
	}

	updated, err := h.connectors.UpdateProvider(
		ctx,
		owner,
		connection.ID,
		connection.Version,
		connection.Workspace,
		connection.Type,
		connection.Provider,
		connection.Scope,
		connection.Status,
		map[string]string{githubAccessExpiresAtConfig: githubTokenExpiry(grant.ExpiresAt)},
		map[string]string{"accessToken": grant.AccessToken, "refreshToken": grant.RefreshToken},
	)
	if err != nil {
		// The refresh token has already been rotated by GitHub: without saving
		// it, the next call could not refresh again.
		return connection, "", huma.NewError(
			http.StatusConflict,
			"Le jeton GitHub renouvelé n’a pas pu être enregistré. Réessayez.",
		)
	}

	return updated, grant.AccessToken, nil
}

// githubCallFailure describes a failed GitHub call for the synchronization
// journal; an expired authorization gets the action the person must take.
func githubCallFailure(prefix string, err error) error {
	if errors.Is(err, platformgithub.ErrUnauthorized) {
		return fmt.Errorf("%s : %s", prefix, githubErrorMessage(githubAuthorizationExpired()))
	}

	var apiErr *platformgithub.APIError
	if errors.As(err, &apiErr) {
		if advice := githubAPIErrorAdvice(apiErr); advice != "" {
			return fmt.Errorf("%s : %s (%w)", prefix, advice, err)
		}
	}

	return fmt.Errorf("%s : %w", prefix, err)
}

// githubAPIErrorAdvice turns a GitHub refusal into the action the person can
// take; an empty string leaves the raw GitHub error alone.
func githubAPIErrorAdvice(err *platformgithub.APIError) string {
	switch {
	case err.RateLimited:
		advice := "limite d’appels GitHub atteinte"
		if !err.RetryAt.IsZero() {
			advice += ", nouvel essai possible après " + err.RetryAt.UTC().Format("15:04") + " UTC"
		}

		return advice
	case err.MissingPermission():
		permission := err.AcceptedPermissions
		if permission == "" {
			permission = "requise"
		}

		return "l’App GitHub n’a pas la permission " + permission + " sur ce dépôt. " +
			"Ajoutez-la dans les réglages de l’App GitHub (Permissions & events), " +
			"puis acceptez la nouvelle permission sur l’installation " +
			"(GitHub → Settings → Applications → Installed GitHub Apps → Configure)"
	case err.StatusCode == http.StatusForbidden:
		return "GitHub refuse l’accès à ce dépôt avec ce compte"
	case err.StatusCode == http.StatusNotFound:
		return "dépôt introuvable ou non couvert par l’installation de l’App GitHub"
	default:
		return ""
	}
}

func githubAuthorizationExpired() error {
	return huma.NewError(
		http.StatusUnprocessableEntity,
		"L’autorisation GitHub a expiré : reconnectez le connecteur GitHub dans les paramètres.",
	)
}
