package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/productivity"
)

type httpIntake struct{ created int }

func (i *httpIntake) CreatePortalRequest(
	_ context.Context,
	_, listID string,
	item productivity.Item,
) (productivity.Item, error) {
	i.created++
	item.ID, item.ListID, item.Status = "r1", listID, "Pending moderation"

	return item, nil
}

func (i *httpIntake) ModeratePortalRequest(context.Context, string, string, string) (productivity.Item, error) {
	return productivity.Item{}, domain.ErrNotFound
}

func (i *httpIntake) ArchiveItem(context.Context, string, string, uint64, bool) (productivity.Item, error) {
	return productivity.Item{}, domain.ErrNotFound
}

func (i *httpIntake) CreateItemComment(context.Context, string, string, string) (productivity.ItemComment, error) {
	return productivity.ItemComment{}, nil
}

type httpRequests struct{ values []portal.Request }

func (r *httpRequests) CreateRequest(_ context.Context, _ string, value portal.Request) error {
	r.values = append(r.values, value)

	return nil
}

func (r *httpRequests) GetRequest(context.Context, string, string) (portal.Request, error) {
	return portal.Request{}, domain.ErrNotFound
}

func (r *httpRequests) ListRequests(context.Context, string, portal.RequestState) ([]portal.Request, error) {
	return r.values, nil
}

func (r *httpRequests) ListRequestsByVisitor(_ context.Context, _, id string) ([]portal.Request, error) {
	var out []portal.Request

	for _, value := range r.values {
		if value.VisitorID == id {
			out = append(out, value)
		}
	}

	return out, nil
}

func (r *httpRequests) UpdateRequest(context.Context, string, portal.Request) error { return nil }

func (r *httpRequests) CountRequestsSince(context.Context, string, string, time.Time) (int, error) {
	return len(r.values), nil
}

func TestPortalRequestsNeedASignedInVisitorOnAPortalHost(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	intake := &httpIntake{}
	h.portal.EnableRequests(&httpRequests{}, intake, nil)
	h.pubs.values = []portal.Publication{{Kind: portal.KindList, ID: "pub", Published: true, AcceptRequests: true}}

	body := `{"title":"Dark mode","description":"Please","contact":"me@example.org"}`

	if status := h.do(
		http.MethodPost,
		visitorPortalHost,
		"/api/public/v1/lists/pub/requests",
		body,
	).StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("anonymous request = %d, want 401", status)
	}

	session := h.signIn()

	if status := h.do(
		http.MethodPost,
		visitorAppHost,
		"/api/public/v1/lists/pub/requests",
		body,
		session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("request from the application host = %d, want 404", status)
	}

	cross := func(origin string) int {
		request, err := http.NewRequest(
			http.MethodPost, h.server.URL+"/api/public/v1/lists/pub/requests", strings.NewReader(body),
		)
		if err != nil {
			t.Fatal(err)
		}

		request.Host = visitorPortalHost
		request.Header.Set("Origin", origin)
		request.AddCookie(session)

		response, err := h.client.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		return response.StatusCode
	}

	if status := cross("https://evil.example.net"); status != http.StatusNotFound {
		t.Fatalf("request from another site = %d, want 404", status)
	}

	if intake.created != 0 {
		t.Fatalf("a refused request created %d items", intake.created)
	}

	response := h.do(http.MethodPost, visitorPortalHost, "/api/public/v1/lists/pub/requests", body, session)
	answer, _ := io.ReadAll(response.Body)

	if response.StatusCode != http.StatusCreated || intake.created != 1 {
		t.Fatalf("request = %d %s", response.StatusCode, answer)
	}

	if strings.Contains(string(answer), "me@example.org") {
		t.Fatalf("the contact address came back on the public API: %s", answer)
	}

	mine := h.get(visitorPortalHost, "/api/public/v1/requests/mine", session)
	list, _ := io.ReadAll(mine.Body)

	if mine.StatusCode != http.StatusOK || !strings.Contains(string(list), "Dark mode") ||
		strings.Contains(string(list), "me@example.org") {
		t.Fatalf("mine = %d %s", mine.StatusCode, list)
	}

	if status := h.get(
		visitorPortalHost,
		"/api/public/v1/requests/mine",
	).StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("anonymous mine = %d, want 401", status)
	}

	if status := h.do(
		http.MethodPost,
		visitorPortalHost,
		"/api/public/v1/lists/private/requests",
		body,
		session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("request on an unpublished list = %d, want 404", status)
	}
}

type solvedCaptcha struct{ token string }

func (c solvedCaptcha) Verify(_ context.Context, token, _ string) (bool, error) {
	return token == c.token, nil
}

func TestPortalRequestsCarryTheAnswerOfTheChallenge(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	intake := &httpIntake{}
	h.portal.EnableRequests(&httpRequests{}, intake, nil)
	h.portal.EnableCaptcha(solvedCaptcha{token: "solved"})
	h.pubs.values = []portal.Publication{{Kind: portal.KindList, ID: "pub", Published: true, AcceptRequests: true}}

	session := h.signIn()
	send := func(body string) int {
		return h.do(
			http.MethodPost, visitorPortalHost, "/api/public/v1/lists/pub/requests", body, session,
		).StatusCode
	}

	if status := send(`{"title":"Dark mode"}`); status != http.StatusUnprocessableEntity || intake.created != 0 {
		t.Fatalf("request without the challenge = %d (%d created), want 422", status, intake.created)
	}

	if status := send(`{"title":"Dark mode","captchaToken":"solved"}`); status != http.StatusCreated {
		t.Fatalf("request with the challenge = %d, want 201", status)
	}
}
