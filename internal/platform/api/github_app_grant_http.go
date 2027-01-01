package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
)

type githubAppGrantInput struct {
	ID string `path:"id"`
}

type githubPermissionGapDTO struct {
	Name     string `json:"name"`
	Required string `json:"required"`
	Current  string `json:"current,omitempty"`
}

type githubAppGrantDTO struct {
	// Checkable is false for a connector without the App credentials
	// (configured by hand): Girdra cannot read the App registration.
	Checkable               bool                     `json:"checkable"`
	UpToDate                bool                     `json:"upToDate"`
	Reason                  string                   `json:"reason,omitempty"`
	ReasonDetail            *message.Detail          `json:"reasonDetail,omitempty"`
	ManifestVersion         string                   `json:"manifestVersion"`
	AppPermissions          []githubPermissionGapDTO `json:"appPermissions"`
	AppEvents               []string                 `json:"appEvents"`
	InstallationPermissions []githubPermissionGapDTO `json:"installationPermissions"`
	InstallationEvents      []string                 `json:"installationEvents"`
	AppSettingsURL          string                   `json:"appSettingsUrl,omitempty"`
	InstallationSettingsURL string                   `json:"installationSettingsUrl,omitempty"`
}

func (g *githubAppGrantDTO) setReason(err error) {
	detail := message.DetailOf(err)
	g.Reason, g.ReasonDetail = detail.Message, codedDetail(detail)
}

type githubAppGrantOutput struct {
	Body githubAppGrantDTO
}

func registerGitHubAppGrant(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/app-grant",
		"get-github-app-grant",
		h.getGitHubAppGrant,
	)
}

func permissionGapDTOs(values []github.PermissionGap) []githubPermissionGapDTO {
	result := make([]githubPermissionGapDTO, 0, len(values))
	for _, value := range values {
		result = append(result, githubPermissionGapDTO(value))
	}

	return result
}

// getGitHubAppGrant compares the App registration and its installation with
// the Girdra manifest. GitHub has no API to change an existing App's
// permissions or events: Girdra shows what to add and where to accept it.
func (h *Handler) getGitHubAppGrant(ctx context.Context, in *githubAppGrantInput) (*githubAppGrantOutput, error) {
	_, connection, err := h.githubConnector(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	oauthBase := strings.TrimRight(h.githubOAuthBaseURL, "/")
	if oauthBase == "" {
		oauthBase = platformgithub.OAuthBaseURL
	}

	result := githubAppGrantDTO{
		ManifestVersion: githubAppManifestVersion, AppPermissions: []githubPermissionGapDTO{},
		AppEvents: []string{}, InstallationPermissions: []githubPermissionGapDTO{}, InstallationEvents: []string{},
	}
	if slug := strings.TrimSpace(connection.Config["appSlug"]); slug != "" {
		result.AppSettingsURL = oauthBase + "/settings/apps/" + url.PathEscape(slug) + "/permissions"
	}

	privateKey := connection.Secrets["privateKey"]
	if strings.TrimSpace(connection.Config["appId"]) == "" || strings.TrimSpace(privateKey) == "" {
		result.setReason(message.GitHubAppKeyMissing.New())

		return &githubAppGrantOutput{Body: result}, nil
	}

	appJWT, err := platformgithub.AppJWT(connection.Config["appId"], privateKey, nowUTC())
	if err != nil {
		result.setReason(message.GitHubAppKeyInvalid.New())

		return &githubAppGrantOutput{Body: result}, nil
	}

	client := h.githubAPIClient()

	app, err := client.GetApp(ctx, appJWT)
	if err != nil {
		result.setReason(githubCallFailure(message.GitHubAppUnreadable, err))

		return &githubAppGrantOutput{Body: result}, nil
	}

	if result.AppSettingsURL == "" && app.Slug != "" {
		result.AppSettingsURL = oauthBase + "/settings/apps/" + url.PathEscape(app.Slug) + "/permissions"
	}

	installation := app
	if installationID, parseErr := strconv.ParseInt(connection.Config["installationId"], 10, 64); parseErr == nil &&
		installationID > 0 {
		installation, err = client.GetAppInstallation(ctx, appJWT, installationID)
		if err != nil {
			result.setReason(githubCallFailure(message.GitHubInstallationUnreadable, err))

			return &githubAppGrantOutput{Body: result}, nil
		}

		id := strconv.FormatInt(installationID, 10)
		if strings.EqualFold(installation.Account.Type, "Organization") && installation.Account.Login != "" {
			result.InstallationSettingsURL = oauthBase + "/organizations/" +
				url.PathEscape(installation.Account.Login) + "/settings/installations/" + id
		} else {
			result.InstallationSettingsURL = oauthBase + "/settings/installations/" + id
		}
	}

	gap := github.CompareAppGrant(app.Permissions, app.Events, installation.Permissions, installation.Events)
	result.Checkable, result.UpToDate = true, gap.Empty()
	result.AppPermissions = permissionGapDTOs(gap.AppPermissions)
	result.AppEvents = append(result.AppEvents, gap.AppEvents...)
	result.InstallationPermissions = permissionGapDTOs(gap.InstallationPermissions)
	result.InstallationEvents = append(result.InstallationEvents, gap.InstallationEvents...)

	return &githubAppGrantOutput{Body: result}, nil
}
