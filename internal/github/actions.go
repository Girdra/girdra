package github

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ActionRun is a read projection of GitHub workflow_run webhook deliveries.
// The webhook inbox remains the only stored source for this view.
type ActionRun struct {
	ID         int64
	WorkflowID int64
	Repository string
	Name       string
	RunNumber  int
	Attempt    int
	Event      string
	Branch     string
	Status     string
	Conclusion string
	URL        string
	Actor      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	HeadSHA    string
	StartedAt  time.Time
}

func DecodeActionRun(payload []byte, repository string) (ActionRun, bool) {
	var value struct {
		Action string `json:"action"`
		Repo   struct {
			FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
		} `json:"repository"`
		Run struct {
			ID         int64  `json:"id"`
			WorkflowID int64  `json:"workflow_id"` //nolint:tagliatelle // GitHub external payload.
			Name       string `json:"name"`
			Number     int    `json:"run_number"`  //nolint:tagliatelle // GitHub external payload.
			Attempt    int    `json:"run_attempt"` //nolint:tagliatelle // GitHub external payload.
			Event      string `json:"event"`
			Branch     string `json:"head_branch"` //nolint:tagliatelle // GitHub external payload.
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			URL        string `json:"html_url"` //nolint:tagliatelle // GitHub external payload.
			Actor      struct {
				Login string `json:"login"`
			} `json:"actor"`
			CreatedAt string `json:"created_at"`     //nolint:tagliatelle // GitHub external payload.
			UpdatedAt string `json:"updated_at"`     //nolint:tagliatelle // GitHub external payload.
			HeadSHA   string `json:"head_sha"`       //nolint:tagliatelle // GitHub external payload.
			StartedAt string `json:"run_started_at"` //nolint:tagliatelle // GitHub external payload.
		} `json:"workflow_run"` //nolint:tagliatelle // GitHub external payload.
	}
	if json.Unmarshal(payload, &value) != nil || value.Run.ID < 1 || value.Run.Number < 1 ||
		!strings.EqualFold(value.Repo.FullName, repository) {
		return ActionRun{}, false
	}

	parsedURL, err := url.Parse(value.Run.URL)
	if err != nil || parsedURL.Scheme != "https" || !strings.EqualFold(parsedURL.Host, "github.com") ||
		parsedURL.User != nil {
		return ActionRun{}, false
	}

	createdAt, _ := time.Parse(time.RFC3339, value.Run.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339, value.Run.UpdatedAt)
	startedAt, _ := time.Parse(time.RFC3339, value.Run.StartedAt)

	return ActionRun{
		ID: value.Run.ID, WorkflowID: value.Run.WorkflowID,
		Repository: value.Repo.FullName, Name: value.Run.Name,
		RunNumber: value.Run.Number, Attempt: value.Run.Attempt,
		Event: value.Run.Event, Branch: value.Run.Branch, Status: value.Run.Status,
		Conclusion: value.Run.Conclusion, URL: value.Run.URL, Actor: value.Run.Actor.Login,
		CreatedAt: createdAt.UTC(), UpdatedAt: updatedAt.UTC(), HeadSHA: value.Run.HeadSHA,
		StartedAt: startedAt.UTC(),
	}, true
}

// ActionRunsFromWebhooks projects the newest accepted delivery for each run.
func ActionRunsFromWebhooks(events []WebhookEvent, allowedRepositories []string) []ActionRun {
	latest := make(map[int64]ActionRun)

	for _, event := range events {
		if event.Event != "workflow_run" || !IsAllowedRepositoryFromList(event.Repository, allowedRepositories) {
			continue
		}

		run, ok := DecodeActionRun(event.Payload, event.Repository)
		if !ok {
			continue
		}

		current, exists := latest[run.ID]
		if !exists || run.UpdatedAt.After(current.UpdatedAt) {
			latest[run.ID] = run
		}
	}

	result := make([]ActionRun, 0, len(latest))
	for _, run := range latest {
		result = append(result, run)
	}

	slices.SortFunc(result, func(left, right ActionRun) int {
		if left.UpdatedAt.After(right.UpdatedAt) {
			return -1
		}

		if left.UpdatedAt.Before(right.UpdatedAt) {
			return 1
		}

		return 0
	})

	return result
}

func IsAllowedRepositoryFromList(repository string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSpace(repository), strings.TrimSpace(candidate)) {
			return true
		}
	}

	return false
}
