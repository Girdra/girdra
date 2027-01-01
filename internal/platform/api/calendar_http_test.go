package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/logging"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
)

type memoryCalendarFeeds struct{ values map[string]calendar.Feed }

func (r *memoryCalendarFeeds) GetFeed(_ context.Context, userID string) (calendar.Feed, error) {
	value, ok := r.values[userID]
	if !ok {
		value = calendar.DefaultFeed(userID)
		r.values[userID] = value
	}

	return value, nil
}

func (r *memoryCalendarFeeds) UpdateFeed(
	ctx context.Context,
	value calendar.Feed,
	expectedVersion int64,
) (calendar.Feed, error) {
	current, _ := r.GetFeed(ctx, value.UserID)
	if current.Version != expectedVersion {
		return calendar.Feed{}, domain.ErrConflict
	}

	value.Version = expectedVersion + 1
	r.values[value.UserID] = value

	return value, nil
}

func (r *memoryCalendarFeeds) FindFeedByTokenHash(_ context.Context, hash string) (calendar.Feed, error) {
	for _, value := range r.values {
		if hash != "" && value.TokenHash == hash {
			return value, nil
		}
	}

	return calendar.Feed{}, domain.ErrNotFound
}

type calendarOrganizationStub struct{}

func (calendarOrganizationStub) GetList(_ context.Context, owner, id string) (productivity.OrganizationList, error) {
	if id != "travaux" || owner != "development@local" {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return productivity.OrganizationList{ID: id, OwnerID: owner, Name: "Travaux"}, nil
}

func (calendarOrganizationStub) ListItems(
	context.Context, string, string, productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	due := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

	return []productivity.Item{{
		ID: "a", PublicID: "HS-9", Title: "Change the filter", Status: "Not started", DueAt: &due,
		Description: "secret description",
	}}, nil
}

func calendarRequest(t *testing.T, method, url, body string, header map[string]string) *http.Response {
	t.Helper()

	request, err := http.NewRequest(method, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	for key, value := range header {
		request.Header.Set(key, value)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	return response
}

func TestCalendarHTTPPublishesPrivateRevocableFeed(t *testing.T) {
	repository := &memoryCalendarFeeds{values: map[string]calendar.Feed{}}
	service := calendar.NewServiceWith(repository, calendarOrganizationStub{}, fixedClock{})

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			AppDomain:     "maison.example",
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigureCalendar(h, service) },
	)
	defer server.Close()

	response := calendarRequest(t, http.MethodPut, server.URL+"/api/v1/apps/calendar",
		`{"version":1,"listIds":["inconnue"],"allDayReminder":"none","timedReminder":"none"}`, nil)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown list status = %d", response.StatusCode)
	}

	response = calendarRequest(t, http.MethodPut, server.URL+"/api/v1/apps/calendar",
		`{"version":1,"listIds":["travaux"],"allDayReminder":"day-before-9h","timedReminder":"30m"}`, nil)

	var configured calendarFeedBody
	if err := json.NewDecoder(response.Body).Decode(&configured); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK || configured.Version != 2 || configured.Active ||
		configured.RefreshInterval != calendar.RefreshInterval {
		t.Fatalf("configure = %d %#v", response.StatusCode, configured)
	}

	response = calendarRequest(t, http.MethodPost, server.URL+"/api/v1/apps/calendar/token", `{"version":2}`, nil)

	var rotated struct {
		Feed  calendarFeedBody `json:"feed"`
		Token string           `json:"token"`
		Path  string           `json:"path"`
	}
	if err := json.NewDecoder(response.Body).Decode(&rotated); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if !rotated.Feed.Active || rotated.Path != CalendarFeedPathPrefix+rotated.Token+".ics" {
		t.Fatalf("rotate = %#v", rotated)
	}

	response, err := http.Get(server.URL + "/api/v1/apps/calendar")
	if err != nil {
		t.Fatal(err)
	}

	read, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if strings.Contains(string(read), rotated.Token) {
		t.Fatalf("the token must only be returned once: %s", read)
	}

	feedURL := server.URL + rotated.Path

	response = calendarRequest(t, http.MethodGet, feedURL, "", nil)
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK ||
		!strings.HasPrefix(response.Header.Get("Content-Type"), "text/calendar") ||
		!strings.Contains(string(body), "SUMMARY:Change the filter") ||
		!strings.Contains(string(body), "https://maison.example/items/HS-9") ||
		strings.Contains(string(body), "secret description") ||
		response.Header.Get("X-Robots-Tag") == "" {
		t.Fatalf("feed = %d %v\n%s", response.StatusCode, response.Header, body)
	}

	etag := response.Header.Get("ETag")

	response = calendarRequest(t, http.MethodGet, feedURL, "", map[string]string{"If-None-Match": etag})
	_ = response.Body.Close()

	if etag == "" || response.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional get = %d, etag %q", response.StatusCode, etag)
	}

	invalidTokenSuffix := "A"
	if strings.HasSuffix(rotated.Token, invalidTokenSuffix) {
		invalidTokenSuffix = "B"
	}

	for _, path := range []string{
		CalendarFeedPathPrefix + rotated.Token,
		CalendarFeedPathPrefix + rotated.Token[:len(rotated.Token)-1] + invalidTokenSuffix + ".ics",
		CalendarFeedPathPrefix + "nope.ics",
	} {
		response = calendarRequest(t, http.MethodGet, server.URL+path, "", nil)
		body, _ = io.ReadAll(response.Body)
		_ = response.Body.Close()

		if response.StatusCode != http.StatusNotFound || string(body) != "Not found" {
			t.Fatalf("%s = %d %q", path, response.StatusCode, body)
		}
	}

	response = calendarRequest(t, http.MethodPost, server.URL+"/api/v1/apps/calendar/token/revoke",
		`{"version":3}`, nil)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("revoke = %d", response.StatusCode)
	}

	response = calendarRequest(t, http.MethodGet, feedURL, "", nil)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked feed = %d", response.StatusCode)
	}
}

func TestCalendarFeedPathIsRedactedInLogs(t *testing.T) {
	if got := logging.LoggedPath(CalendarFeedPathPrefix + "hcal_secret.ics"); strings.Contains(got, "secret") {
		t.Fatalf("logged path = %q", got)
	}

	if got := logging.LoggedPath("/api/v1/apps/calendar"); got != "/api/v1/apps/calendar" {
		t.Fatalf("logged path = %q", got)
	}
}
