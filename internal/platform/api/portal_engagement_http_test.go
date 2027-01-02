package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/productivity"
)

type httpEngagement struct {
	mu     sync.Mutex
	values map[string]portal.Engagement
}

func (e *httpEngagement) Add(_ context.Context, _ string, value portal.Engagement) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.values == nil {
		e.values = map[string]portal.Engagement{}
	}

	if _, ok := e.values[value.ID]; ok {
		return false, nil
	}

	e.values[value.ID] = value

	return true, nil
}

func (e *httpEngagement) Remove(_ context.Context, _, id string) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	_, ok := e.values[id]
	delete(e.values, id)

	return ok, nil
}

func (e *httpEngagement) VoteCounts(_ context.Context, _ string, ids []string) (map[string]int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := map[string]int{}

	for _, value := range e.values {
		if value.Kind != portal.KindVote {
			continue
		}

		for _, id := range ids {
			if id == value.TargetID {
				out[id]++
			}
		}
	}

	return out, nil
}

func (e *httpEngagement) TopVotes(ctx context.Context, owner string) (map[string]int, error) {
	return e.VoteCounts(ctx, owner, []string{"i1", "i2", "i3"})
}

func (e *httpEngagement) VotesOf(_ context.Context, _, visitorID string, ids []string) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	var out []string

	for _, value := range e.values {
		for _, id := range ids {
			if value.Kind == portal.KindVote && value.VisitorID == visitorID && value.TargetID == id {
				out = append(out, id)
			}
		}
	}

	return out, nil
}

func (e *httpEngagement) ReactionsOf(_ context.Context, _, itemID string) ([]portal.Engagement, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	var out []portal.Engagement

	for _, value := range e.values {
		if value.Kind == portal.KindReaction && value.ItemID == itemID {
			out = append(out, value)
		}
	}

	return out, nil
}

func engagementHarness(t *testing.T) *visitorHarness {
	t.Helper()

	h := newVisitorHarness(t, "the-client")
	h.portal.EnableComments(&httpThread{comments: []productivity.ItemComment{{
		ID: "team", ItemID: "i1", Body: "We are on it", Visibility: productivity.CommentPublic, Version: 1,
	}}})
	h.portal.EnableEngagement(&httpEngagement{})
	h.pubs.values = []portal.Publication{{
		Kind: portal.KindList, ID: "pub", Published: true, AcceptRequests: true, AcceptComments: true,
	}}

	return h
}

func TestAVisitorVotesOnceAndTheCountIsReadByEveryone(t *testing.T) {
	h := engagementHarness(t)
	vote := "/api/public/v1/items/i1/vote"

	if status := h.do(http.MethodPut, visitorPortalHost, vote, "").StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("anonymous vote = %d, want 401", status)
	}

	session := h.signIn()

	if status := h.do(http.MethodPut, visitorAppHost, vote, "", session).StatusCode; status != http.StatusNotFound {
		t.Fatalf("vote from the application host = %d, want 404", status)
	}

	if status := h.do(
		http.MethodPut, visitorPortalHost, "/api/public/v1/items/i9/vote", "", session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("vote on an item that is not published = %d, want 404", status)
	}

	for range 2 {
		answer := h.do(http.MethodPut, visitorPortalHost, vote, "", session)
		body, _ := io.ReadAll(answer.Body)

		if answer.StatusCode != http.StatusOK || !strings.Contains(string(body), `"votes":1`) ||
			!strings.Contains(string(body), `"voted":true`) {
			t.Fatalf("vote = %d %s: voting twice still counts once", answer.StatusCode, body)
		}
	}

	list := h.get(visitorPortalHost, "/api/public/v1/lists/pub/items?sort=votes")
	body, _ := io.ReadAll(list.Body)

	if list.StatusCode != http.StatusOK || !strings.Contains(string(body), `"votes":1`) ||
		strings.Contains(string(body), `"voted":true`) {
		t.Fatalf("anonymous list = %d %s: the count is public, the choice is not", list.StatusCode, body)
	}

	mine := h.get(visitorPortalHost, "/api/public/v1/lists/pub/items", session)
	body, _ = io.ReadAll(mine.Body)

	if !strings.Contains(string(body), `"voted":true`) {
		t.Fatalf("the list of the visitor must show their vote: %s", body)
	}

	if status := h.do(http.MethodDelete, visitorPortalHost, vote, "", session).StatusCode; status != http.StatusOK {
		t.Fatalf("unvote = %d", status)
	}
}

func TestAReactionComesFromTheFixedSetAndIsReadByEveryone(t *testing.T) {
	h := engagementHarness(t)
	session := h.signIn()
	path := "/api/public/v1/items/i1/reactions"

	if status := h.do(
		http.MethodPost, visitorPortalHost, path, `{"target":"i1","emoji":"💩","active":true}`, session,
	).StatusCode; status != http.StatusUnprocessableEntity {
		t.Fatalf("an emoji outside the set = %d, want 422", status)
	}

	answer := h.do(http.MethodPost, visitorPortalHost, path, `{"target":"team","emoji":"🎉","active":true}`, session)
	body, _ := io.ReadAll(answer.Body)

	if answer.StatusCode != http.StatusOK || !strings.Contains(string(body), `"count":1`) ||
		!strings.Contains(string(body), `"mine":true`) {
		t.Fatalf("reaction = %d %s", answer.StatusCode, body)
	}

	anonymous := h.get(visitorPortalHost, path)
	body, _ = io.ReadAll(anonymous.Body)

	if !strings.Contains(string(body), `"count":1`) || strings.Contains(string(body), `"mine":true`) {
		t.Fatalf("anonymous reactions = %s", body)
	}

	if status := h.do(
		http.MethodPost, visitorPortalHost, path, `{"target":"nope","emoji":"🎉","active":true}`, session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("a reaction on an unknown comment = %d, want 404", status)
	}
}

func TestABlockedVisitorCannotVote(t *testing.T) {
	h := engagementHarness(t)
	session := h.signIn()

	var id string
	for id = range h.repo.visitors {
	}

	if status := h.do(
		http.MethodPut, visitorAppHost, "/api/v1/settings/portal/visitors/"+id, `{"blocked":true}`,
	).StatusCode; status != http.StatusOK {
		t.Fatalf("block = %d", status)
	}

	if status := h.do(
		http.MethodPut, visitorPortalHost, "/api/public/v1/items/i1/vote", "", session,
	).StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("vote of a blocked visitor = %d, want 401", status)
	}

	votes := h.get(visitorAppHost, "/api/v1/settings/portal/votes")
	body, _ := io.ReadAll(votes.Body)

	if votes.StatusCode != http.StatusOK || strings.Contains(string(body), `"i1":`) {
		t.Fatalf("votes = %d %s: a blocked visitor adds nothing", votes.StatusCode, body)
	}
}
