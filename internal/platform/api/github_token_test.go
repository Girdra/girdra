package api

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	platformgithub "girdra.dev/girdra/internal/platform/github"
)

func TestGitHubCallFailureExplainsMissingPermission(t *testing.T) {
	err := githubCallFailure("Pull Requests GitHub inaccessibles", &platformgithub.APIError{
		Path: "/repos/o/r/pulls", StatusCode: http.StatusForbidden, Status: "403 Forbidden",
		Message: "Resource not accessible by integration", AcceptedPermissions: "pull_requests=read",
	})

	if !strings.Contains(err.Error(), "n’a pas la permission pull_requests=read") ||
		!strings.Contains(err.Error(), "Resource not accessible by integration") {
		t.Fatalf("message = %s", err.Error())
	}

	var apiErr *platformgithub.APIError
	if !errors.As(err, &apiErr) {
		t.Fatal("the GitHub error must stay wrapped")
	}
}

func TestGitHubCallFailureExplainsRateLimit(t *testing.T) {
	err := githubCallFailure("Pull Requests GitHub inaccessibles", &platformgithub.APIError{
		Path: "/repos/o/r/pulls", StatusCode: http.StatusForbidden, Status: "403 Forbidden",
		RateLimited: true, RetryAt: time.Date(2026, 11, 26, 14, 5, 0, 0, time.UTC),
	})

	if !strings.Contains(err.Error(), "limite d’appels GitHub atteinte, nouvel essai possible après 14:05 UTC") {
		t.Fatalf("message = %s", err.Error())
	}
}

func TestGitHubCallFailureExplainsUncoveredRepository(t *testing.T) {
	err := githubCallFailure("Issues GitHub inaccessibles", &platformgithub.APIError{
		Path: "/repos/o/r/issues", StatusCode: http.StatusNotFound, Status: "404 Not Found", Message: "Not Found",
	})

	if !strings.Contains(err.Error(), "non couvert par l’installation") {
		t.Fatalf("message = %s", err.Error())
	}
}
