package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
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
		return connection, "", httpproblem.New(http.StatusUnprocessableEntity, message.GitHubAuthorizationRequired)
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
		return connection, "", httpproblem.New(http.StatusConflict, message.GitHubTokenNotSaved)
	}

	return updated, grant.AccessToken, nil
}

// githubCallFailure describes a failed GitHub call for the synchronization
// journal; an expired authorization gets the action the person must take.
func githubCallFailure(code message.Code, err error) error {
	if errors.Is(err, platformgithub.ErrUnauthorized) {
		return code.Wrap(message.GitHubAuthorizationExpired.As(err))
	}

	if apiErr, ok := errors.AsType[*platformgithub.APIError](err); ok {
		return code.Wrap(githubAPIError(apiErr))
	}

	return code.Wrap(err)
}

// githubAPIError turns a GitHub refusal into the action the person can take.
func githubAPIError(err *platformgithub.APIError) error {
	switch {
	case err.RateLimited && err.RetryAt.IsZero():
		return message.GitHubRateLimited.As(err)
	case err.RateLimited:
		return message.GitHubRateLimitedUntil.As(err, "time", err.RetryAt.UTC().Format("15:04"))
	case err.MissingPermission() && err.AcceptedPermissions != "":
		return message.GitHubPermissionMissing.As(err, "permission", err.AcceptedPermissions)
	case err.StatusCode == http.StatusForbidden:
		return message.GitHubAccessRefused.As(err)
	case err.StatusCode == http.StatusNotFound:
		return message.GitHubRepositoryMissing.As(err)
	default:
		return message.GitHubCallFailed.As(err, "detail", err)
	}
}

func githubAuthorizationExpired() error {
	return httpproblem.New(http.StatusUnprocessableEntity, message.GitHubAuthorizationExpired)
}
