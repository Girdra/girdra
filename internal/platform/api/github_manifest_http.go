package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

const (
	githubManifestStateCookie = "girdra_github_manifest_state"
	githubAppManifestVersion  = "3"
	loopbackIPv4              = "127.0.0.1"
)

type githubManifestStartInput struct {
	Body struct {
		ReturnTo string `json:"returnTo" required:"false"`
		// Organization creates the App under this GitHub organization instead of the personal account, so
		// that the organization can install it.
		Organization string `json:"organization" required:"false"`
	}
}

type githubManifestStartOutput struct {
	SetCookie string `header:"Set-Cookie"`
	Body      struct {
		Action   string         `json:"action"`
		Manifest map[string]any `json:"manifest"`
	}
}

func (h *Handler) registerGitHubManifest(api huma.API) {
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/github/manifest",
		"start-github-app-manifest-registration",
		h.startGitHubAppManifest,
	)
}

func (h *Handler) startGitHubAppManifest(
	ctx context.Context,
	in *githubManifestStartInput,
) (*githubManifestStartOutput, error) {
	if h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	current := h.settings.Current()
	if current == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.SettingsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	returnTo := strings.TrimSpace(in.Body.ReturnTo)
	if returnTo == "" {
		returnTo = "/apps/github/connector"
	}

	if !validLocalReturnTo(returnTo) {
		return nil, httpproblem.New(http.StatusBadRequest, message.ReturnAddressInvalid)
	}

	organization := strings.TrimSpace(in.Body.Organization)
	if organization != "" && !githubOrganizationLogin.MatchString(organization) {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubOrganizationInvalid)
	}

	baseURL, err := githubAppRuntimeBaseURL(current.State.Settings.AppDomain)
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.DomainInvalid)
	}

	setupURL, err := url.Parse(baseURL + returnTo)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadRequest, message.ReturnAddressInvalid)
	}

	// GitHub hands the App credentials over only once: refuse to start when
	// they could not be stored, otherwise the App is created on GitHub and
	// its secrets are lost.
	if err := h.connectors.SecretsReady(); err != nil {
		return nil, connectorProblem(err)
	}

	value, err := h.connectors.Create(
		ctx,
		owner,
		"",
		"github",
		githubProvider,
		connector.ScopeUser,
		map[string]string{"manifestPending": "true"},
		nil,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	stateValue, encodedState, err := github.NewAppManifestState(
		current.State.Settings.SessionSecret,
		owner,
		value.ID,
		returnTo,
		time.Now().UTC(),
	)
	if err != nil {
		_, _ = h.connectors.Archive(ctx, owner, value.ID, value.Version, false)

		return nil, httpproblem.New(http.StatusInternalServerError, message.GitHubAppCreationFailed)
	}

	setupQuery := setupURL.Query()
	setupQuery.Set("github", "manifest-installed")
	setupQuery.Set("githubValue", value.ID)
	setupURL.RawQuery = setupQuery.Encode()

	manifest := map[string]any{
		"name":         "Girdra Projects - " + strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://"),
		"url":          baseURL,
		"description":  "GitHub connector for Girdra",
		"public":       false,
		"redirect_url": baseURL + "/api/github/app-manifest/callback",
		"callback_urls": []string{
			baseURL + "/api/sso/callback",
		},
		"setup_url":                setupURL.String(),
		"request_oauth_on_install": false,
		"default_permissions":      github.ManifestPermissions,
		"default_events":           github.ManifestEvents,
		"hook_attributes": map[string]any{
			"url":                     baseURL + "/api/github/webhook",
			githubWorkflowActiveState: true,
		},
	}

	oauthBase := strings.TrimRight(h.githubOAuthBaseURL, "/")
	if oauthBase == "" {
		oauthBase = platformgithub.OAuthBaseURL
	}

	output := &githubManifestStartOutput{}
	//nolint:gosec // Secure is enabled for HTTPS callbacks; local development may use HTTP.
	output.SetCookie = (&http.Cookie{
		Name:     githubManifestStateCookie,
		Value:    stateValue.Nonce,
		Path:     "/",
		HttpOnly: true,
		Secure:   strings.HasPrefix(baseURL, "https://"),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(time.Hour.Seconds()),
	}).String()
	output.Body.Action = githubAppCreationURL(oauthBase, organization) + "?state=" + url.QueryEscape(encodedState)
	output.Body.Manifest = manifest

	return output, nil
}

// githubOrganizationLogin is the form of a GitHub login: letters, digits and single hyphens.
var githubOrganizationLogin = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

// githubAppCreationURL is the page that registers an App from a manifest: under the user, or under an
// organization when one is given.
func githubAppCreationURL(oauthBase, organization string) string {
	if organization == "" {
		return oauthBase + "/settings/apps/new"
	}

	return oauthBase + "/organizations/" + url.PathEscape(organization) + "/settings/apps/new"
}

func (h *Handler) githubAppManifestCallback(c *gin.Context) {
	current := h.settings.Current()
	if current == nil || h.connectors == nil {
		http.Error(c.Writer, message.SettingsUnavailable.Text(), http.StatusServiceUnavailable)

		return
	}

	cookie, err := c.Cookie(githubManifestStateCookie)
	state, stateErr := github.VerifyOAuthState(
		c.Query("state"),
		current.State.Settings.SessionSecret,
		cookie,
		time.Now().UTC(),
	)
	clearGitHubManifestCookie(c, current.State.Settings.AppDomain)

	if err != nil || stateErr != nil {
		http.Error(
			c.Writer,
			"This creation of a GitHub App is invalid or has expired. Start again from the connector settings.",
			http.StatusBadRequest,
		)

		return
	}

	if c.Query("error") != "" {
		redirectGitHub(c, state.ReturnTo, "manifest-error", "cancelled")

		return
	}

	connection, err := h.connectors.Get(c.Request.Context(), state.OwnerID, state.ConnectorID)
	if err != nil || connection.Provider != githubProvider || connection.Status != connector.StatusPending ||
		connection.ArchivedAt != nil || connection.OwnerID != state.OwnerID {
		redirectGitHub(c, state.ReturnTo, "manifest-error", "connector")

		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	credentials, err := (platformgithub.Client{APIBaseURL: h.githubAPIBaseURL}).ConvertAppManifest(
		ctx,
		c.Query("code"),
	)
	if err != nil {
		_ = c.Error(fmt.Errorf("convert GitHub App manifest for connector %s: %w", connection.ID, err))
		redirectGitHub(c, state.ReturnTo, "manifest-error", "exchange")

		return
	}

	baseURL, err := githubAppRuntimeBaseURL(current.State.Settings.AppDomain)
	if err != nil {
		redirectGitHub(c, state.ReturnTo, "manifest-error", "configuration")

		return
	}

	oauthBase := strings.TrimRight(h.githubOAuthBaseURL, "/")
	if oauthBase == "" {
		oauthBase = platformgithub.OAuthBaseURL
	}

	_, err = h.connectors.UpdateProvider(
		c.Request.Context(),
		state.OwnerID,
		connection.ID,
		connection.Version,
		connection.Workspace,
		connection.Type,
		connection.Provider,
		connection.Scope,
		connector.StatusPending,
		map[string]string{
			"appId":           strconv.FormatInt(credentials.ID, 10),
			"appSlug":         credentials.Slug,
			"manifestVersion": githubAppManifestVersion,
			"appSettingsUrl":  oauthBase + "/settings/apps/" + url.PathEscape(credentials.Slug) + "/permissions",
			"installUrl":      oauthBase + "/apps/" + url.PathEscape(credentials.Slug) + "/installations/new",
			"clientId":        credentials.ClientID,
			"callbackUrl":     baseURL + "/api/sso/callback",
			"manifestPending": "",
		},
		map[string]string{
			"clientSecret":  credentials.ClientSecret,
			"webhookSecret": credentials.WebhookSecret,
			"privateKey":    credentials.PrivateKey,
		},
	)
	if err != nil {
		h.failGitHubManifestSave(c, state.ReturnTo, connection, credentials.Slug, err)

		return
	}

	redirectGitHub(c, state.ReturnTo, "manifest-created", connection.ID)
}

// failGitHubManifestSave records why the credentials GitHub just issued
// could not be stored, archives the pending connector and tells the user
// which App was left on GitHub, since its secrets cannot be fetched again.
func (h *Handler) failGitHubManifestSave(
	c *gin.Context,
	returnTo string,
	connection connector.Connector,
	appSlug string,
	cause error,
) {
	_ = c.Error(fmt.Errorf(
		"save GitHub App %q credentials for connector %s: %w",
		appSlug,
		connection.ID,
		cause,
	))

	reason := "save"

	switch {
	case errors.Is(cause, connector.ErrSecretEncryptionUnavailable):
		reason = "encryption"
	case errors.Is(cause, connector.ErrConflict):
		reason = "conflict"
	}

	if _, err := h.connectors.Archive(
		c.Request.Context(),
		connection.OwnerID,
		connection.ID,
		connection.Version,
		false,
	); err != nil {
		_ = c.Error(fmt.Errorf("archive pending GitHub connector %s: %w", connection.ID, err))
	}

	extra := url.Values{}
	if appSlug != "" {
		extra.Set("githubApp", appSlug)
	}

	redirectGitHubWith(c, returnTo, "manifest-error", reason, extra)
}

func clearGitHubManifestCookie(c *gin.Context, appDomain string) {
	baseURL, _ := githubAppRuntimeBaseURL(appDomain)
	//nolint:gosec // Matches the cookie's HTTPS setting while allowing local HTTP development.
	cookie := (&http.Cookie{
		Name:     githubManifestStateCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   strings.HasPrefix(baseURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	}).String()
	c.Header("Set-Cookie", cookie)
}

func githubAppRuntimeBaseURL(appDomain string) (string, error) {
	host := strings.TrimSpace(appDomain)
	if host == "" || strings.ContainsAny(host, "/?#@") {
		return "", fmt.Errorf("invalid GitHub App runtime domain")
	}

	scheme := "https"
	if strings.HasPrefix(strings.ToLower(host), "localhost") || strings.HasPrefix(host, loopbackIPv4+":") ||
		host == loopbackIPv4 {
		scheme = "http"
	}

	return scheme + "://" + host, nil
}
