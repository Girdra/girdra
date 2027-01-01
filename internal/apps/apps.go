// Package apps stores the per-user presentation choices of the "Apps" menu:
// which integrated apps (GitHub, …) are pinned to the left rail.
//
// The catalog of apps itself is code (each app is a frontend surface backed by
// an existing connector or domain); only the user's pin list is persisted here,
// with an optimistic version like the other user preferences.
package apps

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// MaxPinned bounds the rail so it stays usable on small screens.
const MaxPinned = 12

var appIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// MaxPinnedWorkflows bounds the workflows pinned to lists by one user.
const MaxPinnedWorkflows = 200

const maxPreferenceText = 200

// UserPreferences is the pin list of one user, plus the per-app choices that
// must survive a reload (GitHub filters, pinned workflows). Pinned keeps the
// rail order.
type UserPreferences struct {
	UserID  string
	Version int64
	Pinned  []string
	GitHub  GitHubPreferences
	Home    HomePreferences
}

// HomePreferences stores presentation choices for the personal home screen.
type HomePreferences struct {
	Widgets []string
}

var homeWidgets = []string{"deadlines", "to-process"}

func DefaultHomePreferences() HomePreferences {
	return HomePreferences{Widgets: append([]string(nil), homeWidgets...)}
}

// GitHubPreferences are the GitHub app choices of one user.
type GitHubPreferences struct {
	PullRequestFilters GitHubPullRequestFilters
	PinnedWorkflows    []PinnedWorkflow
}

// GitHubPullRequestFilters are the filters of the Pull requests page; an
// empty value means "all".
type GitHubPullRequestFilters struct {
	WorkspaceID string
	Repository  string
	State       string
	Author      string
	Review      string
	Checks      string
}

// PinnedWorkflow is the workflow whose runs a list linked to a repository
// always shows.
type PinnedWorkflow struct {
	ListID       string
	Repository   string
	WorkflowID   int64
	WorkflowName string
}

var (
	pullRequestStates  = []string{"", "open", "closed"}
	pullRequestReviews = []string{"", "approved", "changes_requested", "pending"}
	pullRequestChecks  = []string{"", "success", "failure", "pending"}
)

type Repository interface {
	GetPreferences(ctx context.Context, userID string) (UserPreferences, error)
	UpdatePreferences(ctx context.Context, value UserPreferences, expectedVersion int64) (UserPreferences, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func normalizeUser(userID string) string {
	return strings.ToLower(strings.TrimSpace(userID))
}

// DefaultPreferences is the state of a user who never pinned anything.
func DefaultPreferences(userID string) UserPreferences {
	return UserPreferences{
		UserID: normalizeUser(userID), Version: 1, Pinned: []string{},
		GitHub: GitHubPreferences{PinnedWorkflows: []PinnedWorkflow{}},
		Home:   DefaultHomePreferences(),
	}
}

func (s *Service) GetPreferences(ctx context.Context, userID string) (UserPreferences, error) {
	userID = normalizeUser(userID)
	if userID == "" {
		return UserPreferences{}, fmt.Errorf("%w: user is required", domain.ErrInvalid)
	}

	return s.repository.GetPreferences(ctx, userID)
}

// UpdatePreferences replaces the pin list. Identifiers are trimmed, must be
// slugs and unique; unknown apps are kept so a frontend rollback does not lose
// a pin (the rail ignores apps it does not know).
func (s *Service) UpdatePreferences(
	ctx context.Context,
	value UserPreferences,
	expectedVersion int64,
) (UserPreferences, error) {
	value.UserID = normalizeUser(value.UserID)
	if value.UserID == "" || expectedVersion < 1 {
		return UserPreferences{}, fmt.Errorf("%w: invalid apps preferences", domain.ErrInvalid)
	}

	if len(value.Pinned) > MaxPinned {
		return UserPreferences{}, message.PinnedAppsLimit.As(domain.ErrInvalid, "max", MaxPinned)
	}

	pinned := make([]string, 0, len(value.Pinned))
	seen := make(map[string]bool, len(value.Pinned))

	for _, raw := range value.Pinned {
		id := strings.TrimSpace(raw)
		if !appIDPattern.MatchString(id) || seen[id] {
			return UserPreferences{}, fmt.Errorf("%w: invalid pinned app %q", domain.ErrInvalid, raw)
		}

		seen[id] = true
		pinned = append(pinned, id)
	}

	value.Pinned = pinned

	github, err := normalizeGitHub(value.GitHub)
	if err != nil {
		return UserPreferences{}, err
	}

	value.GitHub = github

	home, err := normalizeHome(value.Home)
	if err != nil {
		return UserPreferences{}, err
	}

	value.Home = home

	return s.repository.UpdatePreferences(ctx, value, expectedVersion)
}

func normalizeHome(value HomePreferences) (HomePreferences, error) {
	if value.Widgets == nil {
		value = DefaultHomePreferences()
	}

	if len(value.Widgets) > len(homeWidgets) {
		return HomePreferences{}, fmt.Errorf("%w: invalid home widgets", domain.ErrInvalid)
	}

	seen := make(map[string]bool, len(value.Widgets))

	widgets := make([]string, 0, len(value.Widgets))
	for _, widget := range value.Widgets {
		widget = strings.TrimSpace(widget)
		if !slices.Contains(homeWidgets, widget) || seen[widget] {
			return HomePreferences{}, fmt.Errorf("%w: invalid home widget %q", domain.ErrInvalid, widget)
		}

		seen[widget] = true
		widgets = append(widgets, widget)
	}

	return HomePreferences{Widgets: widgets}, nil
}

func normalizeGitHub(value GitHubPreferences) (GitHubPreferences, error) {
	filters := value.PullRequestFilters
	for _, text := range []*string{
		&filters.WorkspaceID, &filters.Repository, &filters.State,
		&filters.Author, &filters.Review, &filters.Checks,
	} {
		*text = strings.TrimSpace(*text)
		if len(*text) > maxPreferenceText {
			return GitHubPreferences{}, message.GitHubFilterTooLong.As(domain.ErrInvalid)
		}
	}

	if !slices.Contains(pullRequestStates, filters.State) ||
		!slices.Contains(pullRequestReviews, filters.Review) ||
		!slices.Contains(pullRequestChecks, filters.Checks) {
		return GitHubPreferences{}, fmt.Errorf("%w: invalid GitHub filter", domain.ErrInvalid)
	}

	if len(value.PinnedWorkflows) > MaxPinnedWorkflows {
		return GitHubPreferences{}, message.PinnedWorkflowsLimit.As(domain.ErrInvalid, "max", MaxPinnedWorkflows)
	}

	pins := make([]PinnedWorkflow, 0, len(value.PinnedWorkflows))
	seen := make(map[string]bool, len(value.PinnedWorkflows))

	for _, pin := range value.PinnedWorkflows {
		pin.ListID = strings.TrimSpace(pin.ListID)
		pin.Repository = strings.ToLower(strings.TrimSpace(pin.Repository))
		pin.WorkflowName = strings.TrimSpace(pin.WorkflowName)
		owner, name, ok := strings.Cut(pin.Repository, "/")

		key := pin.ListID + "|" + pin.Repository
		if pin.ListID == "" || !ok || owner == "" || name == "" || pin.WorkflowID < 1 || seen[key] ||
			len(pin.ListID) > maxPreferenceText || len(pin.Repository) > maxPreferenceText ||
			len(pin.WorkflowName) > maxPreferenceText {
			return GitHubPreferences{}, fmt.Errorf("%w: invalid pinned workflow", domain.ErrInvalid)
		}

		seen[key] = true

		pins = append(pins, pin)
	}

	return GitHubPreferences{PullRequestFilters: filters, PinnedWorkflows: pins}, nil
}
