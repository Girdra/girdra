// Package github is the HTTP adapter for the GitHub connector.
package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrUnauthorized means GitHub rejected the token: it expired or was revoked.
var ErrUnauthorized = errors.New("GitHub token rejected")

// APIError is a GitHub REST answer outside 2xx. It keeps what GitHub says about
// the refusal, so a 403 can be told apart: rate limit, permission the GitHub
// App lacks, or repository the installation does not cover.
type APIError struct {
	Path       string
	StatusCode int
	Status     string
	// Message is GitHub's own explanation, e.g. "Resource not accessible by integration".
	Message string
	// AcceptedPermissions is the X-Accepted-GitHub-Permissions header: the
	// GitHub App permissions that would have allowed the call (e.g. "pull_requests=read").
	AcceptedPermissions string
	// RateLimited is true when the refusal comes from a primary or secondary rate limit.
	RateLimited bool
	// RetryAt is when GitHub allows calls again, zero when unknown.
	RetryAt time.Time
}

func (e *APIError) Error() string {
	value := fmt.Sprintf("GitHub API %s: HTTP %s", e.Path, e.Status)
	if e.Message != "" {
		value += ": " + e.Message
	}

	if e.AcceptedPermissions != "" {
		value += " (permissions acceptées : " + e.AcceptedPermissions + ")"
	}

	return value
}

// MissingPermission reports a refusal caused by the GitHub App permissions.
func (e *APIError) MissingPermission() bool {
	return e.StatusCode == http.StatusForbidden && !e.RateLimited &&
		(e.AcceptedPermissions != "" || strings.Contains(strings.ToLower(e.Message), "not accessible by integration"))
}

const apiErrorBodyLimit = 4096

func newAPIError(path string, response *http.Response) *APIError {
	value := &APIError{Path: path, StatusCode: response.StatusCode, Status: response.Status}

	var body struct {
		Message string `json:"message"`
	}

	if raw, err := io.ReadAll(io.LimitReader(response.Body, apiErrorBodyLimit)); err == nil {
		if json.Unmarshal(raw, &body) == nil {
			value.Message = strings.TrimSpace(body.Message)
		}
	}

	value.AcceptedPermissions = strings.TrimSpace(response.Header.Get("X-Accepted-GitHub-Permissions"))

	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests {
		remaining := strings.TrimSpace(response.Header.Get("X-RateLimit-Remaining"))
		retryAfter := strings.TrimSpace(response.Header.Get("Retry-After"))
		value.RateLimited = response.StatusCode == http.StatusTooManyRequests || remaining == "0" ||
			retryAfter != "" || strings.Contains(strings.ToLower(value.Message), "rate limit")

		if seconds, err := strconv.ParseInt(retryAfter, 10, 64); err == nil && seconds > 0 {
			value.RetryAt = time.Now().UTC().Add(time.Duration(seconds) * time.Second)
		} else if reset, err := strconv.ParseInt(
			strings.TrimSpace(response.Header.Get("X-RateLimit-Reset")), 10, 64,
		); err == nil && remaining == "0" {
			value.RetryAt = time.Unix(reset, 0).UTC()
		}
	}

	return value
}

const (
	DefaultAPIBaseURL = "https://api.github.com"
	OAuthBaseURL      = "https://github.com"
)

type Client struct {
	HTTPClient   *http.Client
	APIBaseURL   string
	OAuthBaseURL string
	ClientID     string
	ClientSecret string
}

type Repository struct {
	ID       int64  `json:"id"`
	NodeID   string `json:"node_id"`   //nolint:tagliatelle // GitHub external payload.
	FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
	Private  bool   `json:"private"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Name string `json:"name"`
}

type User struct {
	ID     int64  `json:"id"`
	NodeID string `json:"node_id"` //nolint:tagliatelle // GitHub external payload.
	Login  string `json:"login"`
	Name   string `json:"name"`
}

type Installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
	} `json:"account"`
}

type installationsResponse struct {
	Installations []Installation `json:"installations"`
}

type installationRepositoriesResponse struct {
	Repositories []Repository `json:"repositories"`
}

type Issue struct {
	Number      int        `json:"number"`
	NodeID      string     `json:"node_id"` //nolint:tagliatelle // GitHub external payload.
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	State       string     `json:"state"`
	StateReason string     `json:"state_reason"` //nolint:tagliatelle // GitHub external payload.
	HTMLURL     string     `json:"html_url"`     //nolint:tagliatelle // GitHub external payload.
	CreatedAt   time.Time  `json:"created_at"`   //nolint:tagliatelle // GitHub external payload.
	UpdatedAt   time.Time  `json:"updated_at"`   //nolint:tagliatelle // GitHub external payload.
	ClosedAt    *time.Time `json:"closed_at"`    //nolint:tagliatelle // GitHub external payload.
	Author      struct {
		Login string `json:"login"`
	} `json:"user"`
	Assignees []struct {
		Login string `json:"login"`
	} `json:"assignees"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Merged      bool      `json:"merged"`
	PullRequest *struct{} `json:"pull_request,omitempty"` //nolint:tagliatelle // GitHub external payload.
}

type PullRequest struct {
	Number  int    `json:"number"`
	NodeID  string `json:"node_id"` //nolint:tagliatelle // GitHub external payload.
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	Draft   bool   `json:"draft"`
	Merged  bool   `json:"merged"`
	HTMLURL string `json:"html_url"` //nolint:tagliatelle // GitHub external payload.
	Author  struct {
		Login string `json:"login"`
	} `json:"user"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	CreatedAt      time.Time  `json:"created_at"`       //nolint:tagliatelle // GitHub external payload.
	UpdatedAt      time.Time  `json:"updated_at"`       //nolint:tagliatelle // GitHub external payload.
	ClosedAt       *time.Time `json:"closed_at"`        //nolint:tagliatelle // GitHub external payload.
	MergedAt       *time.Time `json:"merged_at"`        //nolint:tagliatelle // GitHub external payload.
	MergeCommitSHA string     `json:"merge_commit_sha"` //nolint:tagliatelle // GitHub external payload.
}

type CommitComparison struct {
	Status string `json:"status"`
}

type PullRequestReview struct {
	State string `json:"state"`
}

type CheckRun struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	HeadSHA     string     `json:"head_sha"` //nolint:tagliatelle // GitHub external payload.
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	HTMLURL     string     `json:"html_url"`     //nolint:tagliatelle // GitHub external payload.
	StartedAt   *time.Time `json:"started_at"`   //nolint:tagliatelle // GitHub external payload.
	CompletedAt *time.Time `json:"completed_at"` //nolint:tagliatelle // GitHub external payload.
}

// AppManifestCredentials is returned by GitHub after a manifest registration.
// Treat every credential in this response as secret material.
type AppManifestCredentials struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"`
	ClientID      string `json:"client_id"`      //nolint:tagliatelle // GitHub external payload.
	ClientSecret  string `json:"client_secret"`  //nolint:tagliatelle // GitHub external payload.
	WebhookSecret string `json:"webhook_secret"` //nolint:tagliatelle // GitHub external payload.
	PrivateKey    string `json:"pem"`
}

// ConvertAppManifest exchanges GitHub's short-lived manifest code for the
// credentials generated during app registration.
func (c Client) ConvertAppManifest(ctx context.Context, code string) (AppManifestCredentials, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return AppManifestCredentials{}, errors.New("GitHub App manifest code is required")
	}

	base := strings.TrimRight(c.APIBaseURL, "/")
	if base == "" {
		base = DefaultAPIBaseURL
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		base+"/app-manifests/"+url.PathEscape(code)+"/conversions",
		nil,
	)
	if err != nil {
		return AppManifestCredentials{}, err
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	response, err := c.httpClient().Do(request)
	if err != nil {
		return AppManifestCredentials{}, fmt.Errorf("convert GitHub App manifest: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return AppManifestCredentials{}, fmt.Errorf("convert GitHub App manifest: HTTP %s", response.Status)
	}

	var credentials AppManifestCredentials
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&credentials); err != nil {
		return AppManifestCredentials{}, fmt.Errorf("decode GitHub App manifest credentials: %w", err)
	}

	if credentials.ID <= 0 || credentials.Slug == "" || credentials.ClientID == "" ||
		credentials.ClientSecret == "" || credentials.WebhookSecret == "" || credentials.PrivateKey == "" {
		return AppManifestCredentials{}, errors.New("GitHub App manifest response is incomplete")
	}

	return credentials, nil
}

func (c Client) OAuthURL(state, redirectURI string, scopes []string) (string, error) {
	if strings.TrimSpace(c.ClientID) == "" || strings.TrimSpace(state) == "" {
		return "", fmt.Errorf("GitHub OAuth client and state are required")
	}

	if strings.TrimSpace(redirectURI) == "" {
		return "", fmt.Errorf("GitHub redirect URI is required")
	}

	base := strings.TrimRight(c.OAuthBaseURL, "/")
	if base == "" {
		base = OAuthBaseURL
	}

	query := url.Values{
		"client_id":    []string{c.ClientID},
		"redirect_uri": []string{redirectURI},
		"state":        []string{state},
	}
	if len(scopes) > 0 {
		query.Set("scope", strings.Join(scopes, " "))
	}

	return base + "/login/oauth/authorize?" + query.Encode(), nil
}

// Token is a GitHub user access token. A GitHub App issues tokens that expire
// after eight hours with a refresh token; ExpiresAt is zero when the token
// does not expire.
type Token struct {
	AccessToken           string
	RefreshToken          string
	ExpiresAt             time.Time
	RefreshTokenExpiresAt time.Time
}

func (c Client) Exchange(ctx context.Context, code string) (string, error) {
	token, err := c.ExchangeToken(ctx, code)

	return token.AccessToken, err
}

// ExchangeToken trades an OAuth code for a user access token and keeps the
// refresh token GitHub returns for expiring tokens.
func (c Client) ExchangeToken(ctx context.Context, code string) (Token, error) {
	if strings.TrimSpace(code) == "" {
		return Token{}, fmt.Errorf("GitHub OAuth code and client credentials are required")
	}

	return c.requestToken(ctx, "exchange GitHub OAuth code", url.Values{"code": []string{code}})
}

// RefreshToken renews an expired user access token. GitHub rotates the refresh
// token at the same time, so both must be stored again.
func (c Client) RefreshToken(ctx context.Context, refreshToken string) (Token, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return Token{}, fmt.Errorf("GitHub refresh token is required")
	}

	return c.requestToken(ctx, "refresh GitHub token", url.Values{
		"grant_type":    []string{"refresh_token"},
		"refresh_token": []string{refreshToken},
	})
}

func (c Client) requestToken(ctx context.Context, operation string, body url.Values) (Token, error) {
	if strings.TrimSpace(c.ClientID) == "" || strings.TrimSpace(c.ClientSecret) == "" {
		return Token{}, fmt.Errorf("GitHub OAuth code and client credentials are required")
	}

	base := strings.TrimRight(c.OAuthBaseURL, "/")
	if base == "" {
		base = OAuthBaseURL
	}

	body.Set("client_id", c.ClientID)
	body.Set("client_secret", c.ClientSecret)

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		base+"/login/oauth/access_token",
		strings.NewReader(body.Encode()),
	)
	if err != nil {
		return Token{}, err
	}

	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	now := time.Now().UTC()

	response, err := c.httpClient().Do(request)
	if err != nil {
		return Token{}, fmt.Errorf("%s: %w", operation, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Token{}, fmt.Errorf("%s: HTTP %s", operation, response.Status)
	}

	//nolint:tagliatelle // GitHub external payload.
	var value struct {
		AccessToken           string `json:"access_token"`
		RefreshToken          string `json:"refresh_token"`
		ExpiresIn             int64  `json:"expires_in"`
		RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
		Error                 string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		return Token{}, fmt.Errorf("decode GitHub OAuth token: %w", err)
	}

	if value.AccessToken == "" {
		return Token{}, fmt.Errorf("GitHub OAuth token unavailable: %s", value.Error)
	}

	token := Token{AccessToken: value.AccessToken, RefreshToken: value.RefreshToken}
	if value.ExpiresIn > 0 {
		token.ExpiresAt = now.Add(time.Duration(value.ExpiresIn) * time.Second)
	}

	if value.RefreshTokenExpiresIn > 0 {
		token.RefreshTokenExpiresAt = now.Add(time.Duration(value.RefreshTokenExpiresIn) * time.Second)
	}

	return token, nil
}

func (c Client) CurrentUser(ctx context.Context, token string) (User, error) {
	var value User
	if err := c.get(ctx, token, "/user", &value); err != nil {
		return User{}, err
	}

	return value, nil
}

func (c Client) InstallationRepositories(
	ctx context.Context,
	token string,
	installationID int64,
) ([]Repository, error) {
	repositories := make([]Repository, 0)

	for page := 1; ; page++ {
		path := "/user/installations/" + strconv.FormatInt(installationID, 10) +
			"/repositories?per_page=100&page=" + strconv.Itoa(page)

		var value installationRepositoriesResponse
		if err := c.get(ctx, token, path, &value); err != nil {
			return nil, err
		}

		repositories = append(repositories, value.Repositories...)
		if len(value.Repositories) < 100 {
			return repositories, nil
		}
	}
}

func (c Client) Installations(ctx context.Context, token string) ([]Installation, error) {
	installations := make([]Installation, 0)

	for page := 1; ; page++ {
		var value installationsResponse
		if err := c.get(
			ctx,
			token,
			"/user/installations?per_page=100&page="+strconv.Itoa(page),
			&value,
		); err != nil {
			return nil, err
		}

		installations = append(installations, value.Installations...)
		if len(value.Installations) < 100 {
			return installations, nil
		}
	}
}

func (c Client) GetIssue(
	ctx context.Context,
	token, owner, repository string,
	number int,
) (Issue, error) {
	var value Issue

	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
		"/issues/" + strconv.Itoa(number)
	if err := c.get(ctx, token, path, &value); err != nil {
		return Issue{}, err
	}

	return value, nil
}

func (c Client) ListIssues(
	ctx context.Context,
	token, owner, repository string,
) ([]Issue, error) {
	issues := make([]Issue, 0)

	for page := 1; ; page++ {
		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
			"/issues?state=all&per_page=100&page=" + strconv.Itoa(page)

		var values []Issue
		if err := c.get(ctx, token, path, &values); err != nil {
			return nil, err
		}

		issues = append(issues, values...)
		if len(values) < 100 {
			return issues, nil
		}
	}
}

func (c Client) ListPullRequests(
	ctx context.Context,
	token, owner, repository string,
) ([]PullRequest, error) {
	values := make([]PullRequest, 0)

	for page := 1; ; page++ {
		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
			"/pulls?state=all&per_page=100&page=" + strconv.Itoa(page)

		var pageValues []PullRequest
		if err := c.get(ctx, token, path, &pageValues); err != nil {
			return nil, err
		}

		values = append(values, pageValues...)
		if len(pageValues) < 100 {
			return values, nil
		}
	}
}

// CompareCommits reports whether head contains base. GitHub returns "ahead"
// when the base commit is reachable from the head commit.
func (c Client) CompareCommits(
	ctx context.Context,
	token, owner, repository, base, head string,
) (CommitComparison, error) {
	var comparison CommitComparison
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return comparison, errors.New("both commit references are required")
	}

	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
		"/compare/" + url.PathEscape(base) + "..." + url.PathEscape(head) + "?per_page=1"
	if err := c.get(ctx, token, path, &comparison); err != nil {
		return CommitComparison{}, err
	}

	return comparison, nil
}

func (c Client) ListPullRequestReviews(
	ctx context.Context,
	token, owner, repository string,
	number int,
) ([]PullRequestReview, error) {
	values := make([]PullRequestReview, 0)

	for page := 1; ; page++ {
		var pageValues []PullRequestReview

		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
			"/pulls/" + strconv.Itoa(number) + "/reviews?per_page=100&page=" + strconv.Itoa(page)
		if err := c.get(ctx, token, path, &pageValues); err != nil {
			return nil, err
		}

		values = append(values, pageValues...)
		if len(pageValues) < 100 {
			return values, nil
		}
	}
}

func (c Client) ListCheckRuns(
	ctx context.Context,
	token, owner, repository, ref string,
) ([]CheckRun, error) {
	values := make([]CheckRun, 0)

	for page := 1; ; page++ {
		var value struct {
			CheckRuns []CheckRun `json:"check_runs"` //nolint:tagliatelle // GitHub external payload.
		}

		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
			"/commits/" + url.PathEscape(ref) + "/check-runs?per_page=100&page=" + strconv.Itoa(page)
		if err := c.get(ctx, token, path, &value); err != nil {
			return nil, err
		}

		values = append(values, value.CheckRuns...)
		if len(value.CheckRuns) < 100 {
			return values, nil
		}
	}
}

func (c Client) GetPullRequest(
	ctx context.Context,
	token, owner, repository string,
	number int,
) (Issue, error) {
	var value Issue

	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository) +
		"/pulls/" + strconv.Itoa(number)
	if err := c.get(ctx, token, path, &value); err != nil {
		return Issue{}, err
	}

	return value, nil
}

func (c Client) CreateIssue(
	ctx context.Context,
	token, owner, repository, title, body string,
) (Issue, error) {
	if strings.TrimSpace(title) == "" {
		return Issue{}, fmt.Errorf("GitHub issue title is required")
	}

	payload, err := json.Marshal(map[string]string{"title": title, "body": body})
	if err != nil {
		return Issue{}, err
	}

	base := strings.TrimRight(c.APIBaseURL, "/")
	if base == "" {
		base = DefaultAPIBaseURL
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		base+"/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(repository)+"/issues",
		strings.NewReader(string(payload)),
	)
	if err != nil {
		return Issue{}, err
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	response, err := c.httpClient().Do(request)
	if err != nil {
		return Issue{}, fmt.Errorf("create GitHub issue: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Issue{}, fmt.Errorf("create GitHub issue: HTTP %s", response.Status)
	}

	var value Issue
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		return Issue{}, fmt.Errorf("decode GitHub issue: %w", err)
	}

	return value, nil
}

func (c Client) get(ctx context.Context, token, path string, output any) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("GitHub access token is required")
	}

	base := strings.TrimRight(c.APIBaseURL, "/")
	if base == "" {
		base = DefaultAPIBaseURL
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	for attempt := range 3 {
		response, err := c.httpClient().Do(request)
		if err != nil {
			return fmt.Errorf("call GitHub API: %w", err)
		}

		retry := response.StatusCode == http.StatusTooManyRequests ||
			response.StatusCode >= http.StatusInternalServerError
		if retry && attempt < 2 {
			_ = response.Body.Close()

			delay := time.Duration(attempt+1) * 250 * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}

			continue
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("GitHub API %s: HTTP %s: %w", path, response.Status, ErrUnauthorized)
		}

		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return newAPIError(path, response)
		}

		if err := json.NewDecoder(response.Body).Decode(output); err != nil {
			return fmt.Errorf("decode GitHub API %s: %w", path, err)
		}

		return nil
	}

	return fmt.Errorf("GitHub API %s: retry limit exceeded", path)
}

func (c Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}

	return &http.Client{Timeout: 15 * time.Second}
}

// Workflow is a GitHub Actions workflow definition of a repository.
type Workflow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"` //nolint:tagliatelle // GitHub external payload.
}

// WorkflowRun is a GitHub Actions run as listed by the REST API.
type WorkflowRun struct {
	ID         int64  `json:"id"`
	WorkflowID int64  `json:"workflow_id"` //nolint:tagliatelle // GitHub external payload.
	Name       string `json:"name"`
	RunNumber  int    `json:"run_number"`  //nolint:tagliatelle // GitHub external payload.
	RunAttempt int    `json:"run_attempt"` //nolint:tagliatelle // GitHub external payload.
	Event      string `json:"event"`
	HeadBranch string `json:"head_branch"` //nolint:tagliatelle // GitHub external payload.
	HeadSHA    string `json:"head_sha"`    //nolint:tagliatelle // GitHub external payload.
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"` //nolint:tagliatelle // GitHub external payload.
	Actor      struct {
		Login string `json:"login"`
	} `json:"actor"`
	CreatedAt    time.Time  `json:"created_at"`     //nolint:tagliatelle // GitHub external payload.
	UpdatedAt    time.Time  `json:"updated_at"`     //nolint:tagliatelle // GitHub external payload.
	RunStartedAt *time.Time `json:"run_started_at"` //nolint:tagliatelle // GitHub external payload.
}

// WorkflowJob is a job of a run, with its steps, used to measure progress.
type WorkflowJob struct {
	ID          int64      `json:"id"`
	RunID       int64      `json:"run_id"`      //nolint:tagliatelle // GitHub external payload.
	RunAttempt  int        `json:"run_attempt"` //nolint:tagliatelle // GitHub external payload.
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	HTMLURL     string     `json:"html_url"`     //nolint:tagliatelle // GitHub external payload.
	StartedAt   *time.Time `json:"started_at"`   //nolint:tagliatelle // GitHub external payload.
	CompletedAt *time.Time `json:"completed_at"` //nolint:tagliatelle // GitHub external payload.
	Steps       []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"steps"`
}

func repositoryPath(owner, repository string) string {
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repository)
}

// ListWorkflows returns the workflows of a repository (first 100).
func (c Client) ListWorkflows(ctx context.Context, token, owner, repository string) ([]Workflow, error) {
	var value struct {
		Workflows []Workflow `json:"workflows"`
	}

	if err := c.get(
		ctx,
		token,
		repositoryPath(owner, repository)+"/actions/workflows?per_page=100",
		&value,
	); err != nil {
		return nil, err
	}

	return value.Workflows, nil
}

// ListWorkflowRuns returns the most recent runs of a repository, newest first.
// A positive workflowID restricts them to that workflow; a non-empty event to
// that trigger.
func (c Client) ListWorkflowRuns(
	ctx context.Context,
	token, owner, repository string,
	workflowID int64,
	event string,
	perPage int,
) ([]WorkflowRun, error) {
	path := repositoryPath(owner, repository) + "/actions/runs"
	if workflowID > 0 {
		path = repositoryPath(owner, repository) + "/actions/workflows/" +
			strconv.FormatInt(workflowID, 10) + "/runs"
	}

	query := url.Values{"per_page": []string{strconv.Itoa(perPage)}}
	if event != "" {
		query.Set("event", event)
	}

	var value struct {
		WorkflowRuns []WorkflowRun `json:"workflow_runs"` //nolint:tagliatelle // GitHub external payload.
	}

	if err := c.get(ctx, token, path+"?"+query.Encode(), &value); err != nil {
		return nil, err
	}

	return value.WorkflowRuns, nil
}

// ListRunJobs returns the jobs of the latest attempt of a run.
func (c Client) ListRunJobs(ctx context.Context, token, owner, repository string, runID int64) ([]WorkflowJob, error) {
	var value struct {
		Jobs []WorkflowJob `json:"jobs"`
	}

	path := repositoryPath(owner, repository) + "/actions/runs/" + strconv.FormatInt(runID, 10) +
		"/jobs?filter=latest&per_page=100"
	if err := c.get(ctx, token, path, &value); err != nil {
		return nil, err
	}

	return value.Jobs, nil
}

// GetFileContent returns the decoded content of a file of the default branch.
// It needs the `contents: read` permission of the GitHub App.
func (c Client) GetFileContent(ctx context.Context, token, owner, repository, path string) (string, error) {
	var value struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}

	segments := strings.Split(strings.Trim(path, "/"), "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}

	if err := c.get(
		ctx,
		token,
		repositoryPath(owner, repository)+"/contents/"+strings.Join(segments, "/"),
		&value,
	); err != nil {
		return "", err
	}

	if value.Encoding != "base64" {
		return value.Content, nil
	}

	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(value.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode GitHub file content: %w", err)
	}

	return string(decoded), nil
}
