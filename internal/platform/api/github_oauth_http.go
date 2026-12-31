package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"girdra.dev/girdra/internal/connector"
	"girdra.dev/girdra/internal/github"
	platformgithub "girdra.dev/girdra/internal/platform/github"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
)

const (
	githubOAuthStateCookie = "girdra_github_oauth_state"
	githubProvider         = "github"
)

type githubAuthorizeInput struct {
	ConnectorID string `query:"connectorId"`
	Workspace   string `query:"workspaceId"`
	ReturnTo    string `query:"returnTo"`
}

type githubAuthorizeOutput struct {
	SetCookie string `header:"Set-Cookie"`
	Body      struct {
		URL string `json:"url"`
	}
}

func (h *Handler) registerGitHubOAuth(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/github/authorize",
		"authorize-github-connector",
		h.authorizeGitHub,
	)
}

func (h *Handler) authorizeGitHub(
	ctx context.Context,
	in *githubAuthorizeInput,
) (*githubAuthorizeOutput, error) {
	if h.connectors == nil {
		return nil, huma.NewError(http.StatusServiceUnavailable, "Connecteurs indisponibles.")
	}

	current := h.settings.Current()
	if current == nil {
		return nil, huma.NewError(http.StatusServiceUnavailable, "Configuration indisponible.")
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	connection, err := h.connectors.Get(ctx, owner, in.ConnectorID)
	if err != nil || connection.Provider != githubProvider || connection.ArchivedAt != nil {
		return nil, huma.NewError(http.StatusNotFound, "Connecteur GitHub introuvable.")
	}

	clientID := connection.Config["clientId"]
	clientSecret := connection.Secrets["clientSecret"]

	callbackURL := connection.Config["callbackUrl"]
	if clientID == "" || clientSecret == "" || callbackURL == "" {
		return nil, huma.NewError(http.StatusUnprocessableEntity, "Le connecteur GitHub est incomplet.")
	}

	if !validGitHubCallbackPath(callbackURL) {
		return nil, huma.NewError(
			http.StatusUnprocessableEntity,
			"Le callback GitHub doit utiliser /api/sso/callback ou /api/github/callback.",
		)
	}

	if !validGitHubCallbackForRuntime(callbackURL, current.State.Settings.AppDomain) {
		return nil, huma.NewError(
			http.StatusUnprocessableEntity,
			"Le callback GitHub ne correspond pas au domaine Girdra.",
		)
	}

	workspace := ""
	if connection.Scope == connector.ScopeWorkspace {
		workspace = connection.Workspace
	}

	returnTo := in.ReturnTo
	if returnTo == "" {
		returnTo = "/parametres"
	}

	if !validLocalReturnTo(returnTo) {
		return nil, huma.NewError(http.StatusBadRequest, "Adresse de retour invalide.")
	}

	state, encoded, err := github.NewOAuthState(
		current.State.Settings.SessionSecret,
		owner,
		connection.ID,
		workspace,
		returnTo,
		time.Now().UTC(),
	)
	if err != nil {
		return nil, huma.NewError(http.StatusInternalServerError, "Impossible de préparer la connexion GitHub.")
	}

	client := platformgithub.Client{
		OAuthBaseURL: h.githubOAuthBaseURL,
		APIBaseURL:   h.githubAPIBaseURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
	}

	location, err := client.OAuthURL(
		encoded,
		callbackURL,
		[]string{"read:user", "repo"},
	)
	if err != nil {
		return nil, huma.NewError(http.StatusInternalServerError, "Impossible de préparer la connexion GitHub.")
	}

	cookie := (&http.Cookie{ //nolint:gosec // Secure is enabled for HTTPS callbacks; local development may use HTTP.
		Name:     githubOAuthStateCookie,
		Value:    state.Nonce,
		Path:     "/",
		HttpOnly: true,
		Secure:   strings.HasPrefix(callbackURL, "https://"),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   10 * 60,
	}).String()
	result := &githubAuthorizeOutput{SetCookie: cookie}
	result.Body.URL = location

	return result, nil
}

func (h *Handler) githubCallback(c *gin.Context) {
	current := h.settings.Current()
	if current == nil || h.connectors == nil {
		http.Error(c.Writer, "Configuration indisponible.", http.StatusServiceUnavailable)

		return
	}

	stateValue := strings.TrimSpace(c.Query("state"))

	stateCookie, err := c.Cookie(githubOAuthStateCookie)
	if err != nil {
		http.Error(c.Writer, "État GitHub invalide.", http.StatusBadRequest)

		return
	}

	state, err := github.VerifyOAuthState(
		stateValue,
		current.State.Settings.SessionSecret,
		stateCookie,
		time.Now().UTC(),
	)

	clearGitHubOAuthCookie(c)

	if err != nil {
		http.Error(c.Writer, "État GitHub invalide.", http.StatusBadRequest)

		return
	}

	if providerError := c.Query("error"); providerError != "" {
		redirectGitHub(c, state.ReturnTo, "error", providerError)

		return
	}

	connection, err := h.connectors.Get(c.Request.Context(), state.OwnerID, state.ConnectorID)
	if err != nil || connection.Provider != githubProvider || connection.ArchivedAt != nil {
		redirectGitHub(c, state.ReturnTo, "error", "girdra_connector")

		return
	}

	clientID := connection.Config["clientId"]
	clientSecret := connection.Secrets["clientSecret"]

	callbackURL := connection.Config["callbackUrl"]
	if clientID == "" || clientSecret == "" || callbackURL == "" {
		redirectGitHub(c, state.ReturnTo, "error", "github_connector_config")

		return
	}

	if !validGitHubCallbackPath(callbackURL) {
		redirectGitHub(c, state.ReturnTo, "error", "github_callback_path")

		return
	}

	if !validGitHubCallbackForRuntime(callbackURL, current.State.Settings.AppDomain) {
		redirectGitHub(c, state.ReturnTo, "error", "github_callback_config")

		return
	}

	client := platformgithub.Client{
		OAuthBaseURL: h.githubOAuthBaseURL,
		APIBaseURL:   h.githubAPIBaseURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	grant, err := client.ExchangeToken(ctx, c.Query("code"))
	token := grant.AccessToken

	if err != nil {
		redirectGitHub(c, state.ReturnTo, "error", "oauth_exchange")

		return
	}

	user, err := client.CurrentUser(ctx, token)
	if err != nil {
		redirectGitHub(c, state.ReturnTo, "error", "github_user")

		return
	}

	installations, err := client.Installations(ctx, token)
	if err != nil || len(installations) == 0 {
		redirectGitHub(c, state.ReturnTo, "error", "github_installation")

		return
	}

	config := map[string]string{
		"installationId":            "",
		"accountLogin":              user.Login,
		"repositories":              "",
		githubAccessExpiresAtConfig: githubTokenExpiry(grant.ExpiresAt),
	}
	status := connector.StatusPending

	// Reconnecting an already configured connector only renews its tokens: the
	// installation, the repositories and their list mappings are kept as long
	// as the installation is still reachable with the new authorization.
	reconnected := githubReconnectionKeepsConfiguration(connection, user.Login, installations)
	if reconnected {
		config["installationId"] = connection.Config["installationId"]
		config["repositories"] = connection.Config["repositories"]
		status = connection.Status
	}

	value, err := h.connectors.UpdateProvider(
		ctx,
		state.OwnerID,
		connection.ID,
		connection.Version,
		connection.Workspace,
		connection.Type,
		connection.Provider,
		connection.Scope,
		status,
		config,
		map[string]string{"accessToken": token, "refreshToken": grant.RefreshToken},
	)
	if err != nil {
		redirectGitHub(c, state.ReturnTo, "error", "girdra_connector")

		return
	}

	if reconnected {
		redirectGitHub(c, state.ReturnTo, "reconnected", value.ID)

		return
	}

	redirectGitHub(c, state.ReturnTo, "choose", value.ID)
}

// githubReconnectionKeepsConfiguration tells whether a new authorization can
// keep the connector configuration: same GitHub account, an installation and
// repositories already chosen, and that installation still visible.
func githubReconnectionKeepsConfiguration(
	connection connector.Connector,
	login string,
	installations []platformgithub.Installation,
) bool {
	installationID := strings.TrimSpace(connection.Config["installationId"])
	if installationID == "" || strings.TrimSpace(connection.Config["repositories"]) == "" ||
		connection.Status != connector.StatusActive {
		return false
	}

	if previous := strings.TrimSpace(connection.Config["accountLogin"]); previous != "" &&
		!strings.EqualFold(previous, login) {
		return false
	}

	for _, installation := range installations {
		if strconv.FormatInt(installation.ID, 10) == installationID {
			return true
		}
	}

	return false
}

func clearGitHubOAuthCookie(c *gin.Context) {
	cookie := (&http.Cookie{ //nolint:gosec // Matches the callback cookie used by the configured environment.
		Name:     githubOAuthStateCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}).String()
	c.Header("Set-Cookie", cookie)
}

func redirectGitHub(c *gin.Context, returnTo, key, value string) {
	redirectGitHubWith(c, returnTo, key, value, nil)
}

// redirectGitHubWith adds extra query parameters, such as the slug of a
// GitHub App the user has to clean up, to the GitHub return redirect.
func redirectGitHubWith(c *gin.Context, returnTo, key, value string, extra url.Values) {
	target, err := url.Parse(returnTo)
	if err != nil || !validLocalReturnTo(returnTo) {
		target = &url.URL{Path: "/parametres"}
	}

	query := target.Query()
	query.Set("github", key)
	query.Set("githubValue", value)

	for name, values := range extra {
		for _, item := range values {
			query.Add(name, item)
		}
	}

	target.RawQuery = query.Encode()
	c.Redirect(http.StatusFound, target.String())
}

func validLocalReturnTo(value string) bool {
	parsed, err := url.Parse(value)

	return err == nil && strings.HasPrefix(parsed.Path, "/") &&
		!strings.HasPrefix(parsed.Path, "//") &&
		parsed.Host == "" && parsed.User == nil
}

func validGitHubCallbackForRuntime(value, appDomain string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}

	if !validGitHubCallbackPath(value) {
		return false
	}

	if parsed.Hostname() == "localhost" || parsed.Hostname() == loopbackIPv4 ||
		parsed.Hostname() == "::1" {
		return parsed.Scheme == schemeHTTP || parsed.Scheme == schemeHTTPS
	}

	return parsed.Scheme == "https" &&
		strings.EqualFold(parsed.Hostname(), strings.TrimSuffix(appDomain, "."))
}

func validGitHubCallbackPath(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}

	return parsed.Path == "/api/sso/callback" || parsed.Path == "/api/github/callback"
}
