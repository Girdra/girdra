package portal

import (
	"context"
	"errors"
	"sync"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

type memoryEngagement struct {
	mu     sync.Mutex
	values map[string]Engagement
}

func (m *memoryEngagement) Add(_ context.Context, _ string, value Engagement) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.values == nil {
		m.values = map[string]Engagement{}
	}

	if _, ok := m.values[value.ID]; ok {
		return false, nil
	}

	m.values[value.ID] = value

	return true, nil
}

func (m *memoryEngagement) Remove(_ context.Context, _, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	_, ok := m.values[id]
	delete(m.values, id)

	return ok, nil
}

func (m *memoryEngagement) votes(filter func(Engagement) bool) map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := map[string]int{}

	for _, value := range m.values {
		if value.Kind == KindVote && filter(value) {
			out[value.TargetID]++
		}
	}

	return out
}

func (m *memoryEngagement) VoteCounts(_ context.Context, _ string, ids []string) (map[string]int, error) {
	return m.votes(func(value Engagement) bool {
		for _, id := range ids {
			if id == value.TargetID {
				return true
			}
		}

		return false
	}), nil
}

func (m *memoryEngagement) TopVotes(context.Context, string) (map[string]int, error) {
	return m.votes(func(Engagement) bool { return true }), nil
}

func (m *memoryEngagement) VotesOf(_ context.Context, _, visitorID string, ids []string) ([]string, error) {
	var out []string

	for id := range m.votes(func(value Engagement) bool { return value.VisitorID == visitorID }) {
		for _, want := range ids {
			if want == id {
				out = append(out, id)
			}
		}
	}

	return out, nil
}

func (m *memoryEngagement) ReactionsOf(_ context.Context, _, itemID string) ([]Engagement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var out []Engagement

	for _, value := range m.values {
		if value.Kind == KindReaction && value.ItemID == itemID {
			out = append(out, value)
		}
	}

	return out, nil
}

func engagementService(t *testing.T, requests bool) *Service {
	t.Helper()

	service, _ := threadService(t, true)
	store := &memoryEngagement{}
	service.EnableEngagement(store)

	if _, err := service.Save(context.Background(), "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, AcceptComments: true, AcceptRequests: requests,
	}); err != nil {
		t.Fatal(err)
	}

	return service
}

func TestAVisitorVotesOncePerItemAndCanTakeTheVoteBack(t *testing.T) {
	ctx := context.Background()
	service := engagementService(t, true)
	one, two := Voter{ID: "v1"}, Voter{ID: "v2"}

	for range 3 {
		if _, err := service.Vote(ctx, "owner", one, "i1"); err != nil {
			t.Fatal(err)
		}
	}

	state, err := service.Vote(ctx, "owner", two, "i1")
	if err != nil || state.Votes != 2 || !state.Voted {
		t.Fatalf("state = %+v, %v: two visitors, two votes", state, err)
	}

	if state, err = service.Unvote(ctx, "owner", one, "i1"); err != nil || state.Votes != 1 || state.Voted {
		t.Fatalf("state = %+v, %v after taking the vote back", state, err)
	}
}

func TestVotesAreOnlyForPublishedItemsOfAListThatTakesRequests(t *testing.T) {
	ctx := context.Background()

	closed := engagementService(t, false)
	if _, err := closed.Vote(ctx, "owner", Voter{ID: "v1"}, "i1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("vote where requests are closed: %v", err)
	}

	open := engagementService(t, true)

	for _, id := range []string{"i2", "i4", "unknown"} {
		if _, err := open.Vote(ctx, "owner", Voter{ID: "v1"}, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("vote on %s: %v, want not found", id, err)
		}
	}
}

func TestTheVoteCountIsComputedAndSortsThePublicList(t *testing.T) {
	ctx := context.Background()
	service := engagementService(t, true)

	items, err := service.Items(ctx, "owner", "l1", "")
	if err != nil || len(items) < 2 {
		t.Fatalf("items = %d, %v", len(items), err)
	}

	last := items[len(items)-1].ID
	for _, voter := range []string{"v1", "v2"} {
		if _, err = service.Vote(ctx, "owner", Voter{ID: voter}, last); err != nil {
			t.Fatal(err)
		}
	}

	page, err := service.ItemsPageSorted(ctx, "owner", "l1", "", "", true, 0, "")
	if err != nil || page.Items[0].ID != last || page.Items[0].Votes != 2 {
		t.Fatalf("first = %+v, %v: the most voted item comes first", page.Items[0], err)
	}

	totals, err := service.VoteTotals(ctx, "owner")
	if err != nil || totals[last] != 2 {
		t.Fatalf("totals = %v, %v", totals, err)
	}
}

func TestReactionsComeFromAFixedSetOnePerEmojiPerVisitor(t *testing.T) {
	ctx := context.Background()
	service := engagementService(t, true)
	one, two := Voter{ID: "v1"}, Voter{ID: "v2"}

	if err := service.React(ctx, "owner", one, "i1", "i1", "💩", true); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("an emoji outside the set: %v", err)
	}

	for range 2 {
		if err := service.React(ctx, "owner", one, "i1", "i1", "👍", true); err != nil {
			t.Fatal(err)
		}
	}

	if err := service.React(ctx, "owner", two, "i1", "team", "👍", true); err != nil {
		t.Fatal(err)
	}

	if err := service.React(ctx, "owner", two, "i1", "private", "👍", true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a reaction on an internal comment: %v, want not found", err)
	}

	values, err := service.Reactions(ctx, "owner", "v1", "i1")
	if err != nil || len(values) != 2 {
		t.Fatalf("reactions = %+v, %v", values, err)
	}

	for _, value := range values {
		if value.Count != 1 || value.Mine != (value.TargetID == "i1") {
			t.Fatalf("reaction = %+v", value)
		}
	}

	if err = service.React(ctx, "owner", one, "i1", "i1", "👍", false); err != nil {
		t.Fatal(err)
	}

	if values, _ = service.Reactions(ctx, "owner", "", "i1"); len(values) != 1 || values[0].Mine {
		t.Fatalf("reactions = %+v: an anonymous reader has nothing of their own", values)
	}
}

func TestVotesAndReactionsAreRateLimitedPerVisitor(t *testing.T) {
	ctx := context.Background()
	service := engagementService(t, true)

	var err error

	for range engagementsPerHour + 1 {
		_, err = service.Vote(ctx, "owner", Voter{ID: "v1"}, "i1")
	}

	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestTheAddressOfTheRulesIsAPlainHTTPSAddress(t *testing.T) {
	ctx := context.Background()
	service, _ := fixture()

	for _, bad := range []string{
		"http://example.org/rules", "javascript:alert(1)", "https://user:pw@example.org/rules",
		"https://example.org/a b", "//example.org", "ftp://example.org",
	} {
		_, err := service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true, RulesURL: bad})
		if !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%q: %v, want invalid", bad, err)
		}
	}

	saved, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, RulesURL: "  https://example.org/conduct  ",
	})
	if err != nil || saved.RulesURL != "https://example.org/conduct" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}

	lists, err := service.Lists(ctx, "owner")
	if err != nil || len(lists) == 0 || lists[0].RulesURL != "https://example.org/conduct" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}
}
