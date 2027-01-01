package visitor

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type memory struct {
	visitors map[string]Visitor
	sessions map[string]Session
}

func newMemory() *memory {
	return &memory{visitors: map[string]Visitor{}, sessions: map[string]Session{}}
}

func (m *memory) Upsert(_ context.Context, value Visitor) (Visitor, error) {
	for id, existing := range m.visitors {
		if existing.Provider == value.Provider && existing.ProviderID == value.ProviderID {
			existing.Login, existing.AvatarURL, existing.LastSeenAt = value.Login, value.AvatarURL, value.LastSeenAt
			m.visitors[id] = existing

			return existing, nil
		}
	}

	m.visitors[value.ID] = value

	return value, nil
}

func (m *memory) Get(_ context.Context, id string) (Visitor, error) {
	value, ok := m.visitors[id]
	if !ok {
		return Visitor{}, domain.ErrNotFound
	}

	return value, nil
}

func (m *memory) List(context.Context) ([]Visitor, error) {
	out := []Visitor{}
	for _, value := range m.visitors {
		out = append(out, value)
	}

	return out, nil
}

func (m *memory) SetBlocked(_ context.Context, id string, blocked bool) error {
	value := m.visitors[id]
	value.Blocked = blocked
	m.visitors[id] = value

	return nil
}

func (m *memory) CreateSession(_ context.Context, value Session) error {
	m.sessions[value.TokenHash] = value

	return nil
}

func (m *memory) FindSession(_ context.Context, hash string) (Session, error) {
	value, ok := m.sessions[hash]
	if !ok {
		return Session{}, domain.ErrNotFound
	}

	return value, nil
}

func (m *memory) DeleteSession(_ context.Context, hash string) error {
	delete(m.sessions, hash)

	return nil
}

func (m *memory) DeleteSessionsOf(_ context.Context, visitorID string) error {
	for hash, session := range m.sessions {
		if session.VisitorID == visitorID {
			delete(m.sessions, hash)
		}
	}

	return nil
}

func TestSignInKeepsOnlyThePublicProfileAndHashesTheSession(t *testing.T) {
	ctx := context.Background()
	repo := newMemory()
	service := NewService(repo)

	token, value, err := service.SignIn(ctx, Profile{Provider: ProviderGitHub, ProviderID: 42, Login: " octocat "})
	if err != nil || token == "" {
		t.Fatalf("SignIn = %q, %v", token, err)
	}

	if value.Login != "octocat" || value.AvatarURL != "https://avatars.githubusercontent.com/u/42?v=4" {
		t.Fatalf("visitor = %+v", value)
	}

	if _, stored := repo.sessions[token]; stored {
		t.Fatal("the session is stored under the cookie value instead of its hash")
	}

	again, err := service.Authenticate(ctx, token)
	if err != nil || again.ID != value.ID {
		t.Fatalf("Authenticate = %+v, %v", again, err)
	}

	// The same GitHub account is the same visitor, with its login refreshed.
	_, renamed, err := service.SignIn(ctx, Profile{Provider: ProviderGitHub, ProviderID: 42, Login: "octo"})
	if err != nil || renamed.ID != value.ID || renamed.Login != "octo" || len(repo.visitors) != 1 {
		t.Fatalf("second sign-in = %+v, %v (visitors: %d)", renamed, err, len(repo.visitors))
	}
}

func TestSignInRejectsWhatIsNotAGitHubAccount(t *testing.T) {
	service := NewService(newMemory())

	for _, profile := range []Profile{
		{Provider: "other", ProviderID: 1, Login: "a"},
		{Provider: ProviderGitHub, ProviderID: 0, Login: "a"},
		{Provider: ProviderGitHub, ProviderID: 1, Login: "  "},
	} {
		if _, _, err := service.SignIn(context.Background(), profile); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("SignIn(%+v) = %v, want invalid", profile, err)
		}
	}
}

func TestBlockingClosesSessionsAndRefusesANewSignIn(t *testing.T) {
	ctx := context.Background()
	service := NewService(newMemory())
	profile := Profile{Provider: ProviderGitHub, ProviderID: 7, Login: "troll"}

	token, value, err := service.SignIn(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.SetBlocked(ctx, value.ID, true); err != nil {
		t.Fatal(err)
	}

	if _, err = service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("a blocked visitor still authenticates: %v", err)
	}

	if _, _, err = service.SignIn(ctx, profile); !errors.Is(err, ErrBlocked) {
		t.Fatalf("a blocked visitor signs in again: %v", err)
	}

	if _, err = service.SetBlocked(ctx, "missing", true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown visitor = %v", err)
	}

	if _, err = service.SetBlocked(ctx, value.ID, false); err != nil {
		t.Fatal(err)
	}

	if _, _, err = service.SignIn(ctx, profile); err != nil {
		t.Fatalf("an unblocked visitor cannot sign in: %v", err)
	}
}

func TestSessionExpiresAndSignOutClosesIt(t *testing.T) {
	ctx := context.Background()
	service := NewService(newMemory())

	token, _, err := service.SignIn(ctx, Profile{Provider: ProviderGitHub, ProviderID: 1, Login: "a"})
	if err != nil {
		t.Fatal(err)
	}

	if err = service.SignOut(ctx, token); err != nil {
		t.Fatal(err)
	}

	if _, err = service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("signed-out session = %v", err)
	}

	token, _, _ = service.SignIn(ctx, Profile{Provider: ProviderGitHub, ProviderID: 1, Login: "a"})
	service.now = func() time.Time { return time.Now().Add(SessionTTL + time.Minute) }

	if _, err = service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session = %v", err)
	}

	for _, token = range []string{"", "unknown", string(make([]byte, 300))} {
		if _, err = service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate(%q) = %v", token, err)
		}
	}
}
