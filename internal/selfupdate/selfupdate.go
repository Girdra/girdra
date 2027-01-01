// Package selfupdate tells the owner that a newer release exists and records
// the request to deploy it.
//
// The API never deploys anything itself: a container holds no Docker socket.
// A small agent on the host polls the API with a shared token, carries out the
// request (backup, update, health check) and reports its progress back. While
// the feature is off, nothing leaves the server and no request is accepted.
package selfupdate

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// Statuses of a deployment request.
const (
	StatusRequested = "requested"
	StatusRunning   = "running"
	StatusDone      = "done"
	StatusFailed    = "failed"
)

const (
	// DefaultRepository is the GitHub repository whose releases are followed.
	DefaultRepository = "Girdra/girdra"
	defaultAPI        = "https://api.github.com"
	cacheTTL          = 6 * time.Hour
	errorCacheTTL     = 10 * time.Minute
	// staleAfter lets a new request replace one the agent never finished.
	staleAfter     = time.Hour
	maxMessage     = 500
	maxReleaseBody = 1 << 20
)

// Request is the deployment asked from the app.
type Request struct {
	Version     string
	RequestedBy string
	RequestedAt time.Time
	UpdatedAt   time.Time
	Status      string
	Message     string
}

// Active reports whether the agent still has to act on, or is carrying out, the request.
func (r Request) Active(now time.Time) bool {
	return (r.Status == StatusRequested || r.Status == StatusRunning) && now.Sub(r.UpdatedAt) < staleAfter
}

// State is what survives a restart of the API, which a deployment causes.
type State struct {
	Request     *Request
	AgentSeenAt time.Time
}

// Repository persists the single state document.
type Repository interface {
	Load(ctx context.Context) (State, error)
	SaveRequest(ctx context.Context, request Request) error
	TouchAgent(ctx context.Context, at time.Time) error
}

// Options configure the service.
type Options struct {
	Enabled        bool
	AgentToken     string
	CurrentVersion string
	Repository     string
	// APIURL replaces the GitHub API address, for tests.
	APIURL string
}

// Service implements the update check and the deployment requests.
type Service struct {
	options Options
	repo    Repository
	client  *http.Client
	now     func() time.Time

	mu      sync.Mutex
	latest  Release
	checked time.Time
	checkOK bool
}

// Release is the latest published version.
type Release struct {
	Version string
	URL     string
}

// NewService builds the service from the options.
func NewService(options Options, repo Repository) *Service {
	if options.Repository == "" {
		options.Repository = DefaultRepository
	}

	if options.APIURL == "" {
		options.APIURL = defaultAPI
	}

	return &Service{
		options: options, repo: repo, now: time.Now,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// Status is the state shown to the owner.
type Status struct {
	Enabled         bool
	Current         string
	Latest          string
	ReleaseURL      string
	UpdateAvailable bool
	CheckFailed     bool
	AgentConfigured bool
	AgentSeenAt     time.Time
	Request         *Request
}

// Status reads the current and the expected version. When the feature is off
// it answers without contacting anyone.
func (s *Service) Status(ctx context.Context) (Status, error) {
	status := Status{Enabled: s.options.Enabled, Current: s.options.CurrentVersion}
	if !s.options.Enabled {
		return status, nil
	}

	state, err := s.repo.Load(ctx)
	if err != nil {
		return Status{}, err
	}

	release, ok := s.release(ctx)
	status.Latest = release.Version
	status.ReleaseURL = release.URL
	status.CheckFailed = !ok
	status.UpdateAvailable = ok && Newer(release.Version, s.options.CurrentVersion)
	status.AgentConfigured = s.options.AgentToken != ""
	status.AgentSeenAt = state.AgentSeenAt
	status.Request = state.Request

	return status, nil
}

// RequestDeploy records the request to deploy the latest release.
func (s *Service) RequestDeploy(ctx context.Context, by string) (Status, error) {
	if !s.options.Enabled {
		return Status{}, message.UpdatesDisabled.As(domain.ErrNotFound)
	}

	if s.options.AgentToken == "" {
		return Status{}, message.UpdateAgentMissing.As(domain.ErrInvalid)
	}

	state, err := s.repo.Load(ctx)
	if err != nil {
		return Status{}, err
	}

	now := s.now().UTC()
	if state.Request != nil && state.Request.Active(now) {
		return Status{}, message.UpdateInProgress.As(domain.ErrConflict)
	}

	release, ok := s.release(ctx)
	if !ok || !Newer(release.Version, s.options.CurrentVersion) {
		return Status{}, message.UpdateNotAvailable.As(domain.ErrConflict)
	}

	err = s.repo.SaveRequest(ctx, Request{
		Version: release.Version, RequestedBy: by, RequestedAt: now, UpdatedAt: now, Status: StatusRequested,
	})
	if err != nil {
		return Status{}, err
	}

	return s.Status(ctx)
}

// AuthorizeAgent checks the token of the host agent.
func (s *Service) AuthorizeAgent(token string) bool {
	expected := s.options.AgentToken

	return s.options.Enabled && expected != "" &&
		subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

// Pending is what the agent polls: the request to carry out, if any. Polling
// counts as a sign of life.
func (s *Service) Pending(ctx context.Context) (*Request, error) {
	now := s.now().UTC()
	if err := s.repo.TouchAgent(ctx, now); err != nil {
		return nil, err
	}

	state, err := s.repo.Load(ctx)
	if err != nil {
		return nil, err
	}

	if state.Request == nil || state.Request.Status != StatusRequested {
		return nil, nil //nolint:nilnil // no request is a normal answer
	}

	return state.Request, nil
}

// Report records the progress of the deployment, as told by the agent.
func (s *Service) Report(ctx context.Context, status, text string) error {
	switch status {
	case StatusRunning, StatusDone, StatusFailed:
	default:
		return message.UpdateStatusInvalid.As(domain.ErrInvalid)
	}

	state, err := s.repo.Load(ctx)
	if err != nil {
		return err
	}

	if state.Request == nil {
		return message.UpdateNotAvailable.As(domain.ErrConflict)
	}

	request := *state.Request
	request.Status = status
	request.Message = truncate(strings.TrimSpace(text), maxMessage)
	request.UpdatedAt = s.now().UTC()

	return s.repo.SaveRequest(ctx, request)
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}

	return string(runes[:limit])
}

// release returns the latest release, from the cache when it is recent. The
// boolean is false when the check failed and no earlier answer exists.
func (s *Service) release(ctx context.Context) (Release, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if !s.checked.IsZero() {
		ttl := cacheTTL
		if !s.checkOK {
			ttl = errorCacheTTL
		}

		if now.Sub(s.checked) < ttl {
			return s.latest, s.checkOK || s.latest.Version != ""
		}
	}

	release, err := s.fetch(ctx)

	s.checked = now
	s.checkOK = err == nil

	if err == nil {
		s.latest = release
	}

	return s.latest, s.latest.Version != ""
}

func (s *Service) fetch(ctx context.Context) (Release, error) {
	url := strings.TrimRight(s.options.APIURL, "/") + "/repos/" + s.options.Repository + "/releases/latest"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, fmt.Errorf("build release request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "girdra-update-check")

	resp, err := s.client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("read latest release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("read latest release: status %d", resp.StatusCode)
	}

	//nolint:tagliatelle // The field names are those of the GitHub API.
	var body struct {
		Tag        string `json:"tag_name"`
		URL        string `json:"html_url"`
		Prerelease bool   `json:"prerelease"`
		Draft      bool   `json:"draft"`
	}

	if err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, maxReleaseBody)).Decode(&body); err != nil {
		return Release{}, fmt.Errorf("decode latest release: %w", err)
	}

	if _, ok := parseVersion(body.Tag); !ok || body.Draft || body.Prerelease {
		return Release{}, fmt.Errorf("latest release %q is not a stable version", body.Tag)
	}

	return Release{Version: body.Tag, URL: body.URL}, nil
}

// Newer reports whether candidate is a higher stable version than current.
// An unreadable current version (a development build) is never outdated.
func Newer(candidate, current string) bool {
	next, ok := parseVersion(candidate)
	if !ok {
		return false
	}

	now, ok := parseVersion(current)
	if !ok {
		return false
	}

	for i := range next {
		if next[i] != now[i] {
			return next[i] > now[i]
		}
	}

	return false
}

func parseVersion(value string) ([3]int, bool) {
	value = strings.TrimPrefix(strings.TrimSpace(value), "v")
	if i := strings.IndexAny(value, "+"); i >= 0 {
		value = value[:i]
	}

	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}

	var out [3]int

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}, false
		}

		out[i] = n
	}

	return out, true
}
