// Package visitor is the identity of the people who sign in to the public
// portal. A visitor is not a member of the household: it has no access to the
// application, only a name to put on what it writes in the portal.
package visitor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
)

// ProviderGitHub is the only sign-in method today.
const ProviderGitHub = "github"

// SessionTTL is how long a portal session lasts without signing in again.
const SessionTTL = 30 * 24 * time.Hour

// avatarBase serves the public avatar of a GitHub account from its number.
const avatarBase = "https://avatars.githubusercontent.com/u/"

// Visitor is what the portal keeps about a person: the GitHub number, the
// login and the public avatar, and nothing else (no e-mail, no token).
type Visitor struct {
	ID         string
	Provider   string
	ProviderID string
	Login      string
	AvatarURL  string
	Blocked    bool
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// Profile is the identity an external provider vouches for.
type Profile struct {
	Provider   string
	ProviderID int64
	Login      string
}

// Session links a cookie to a visitor. Only the hash of the cookie is stored.
type Session struct {
	TokenHash string
	VisitorID string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Repository stores visitors and their sessions.
type Repository interface {
	// Upsert creates the visitor of a provider account, or refreshes its login
	// and last seen date, and returns what is stored. The ID and Blocked of an
	// existing visitor are never changed.
	Upsert(ctx context.Context, value Visitor) (Visitor, error)
	Get(ctx context.Context, id string) (Visitor, error)
	List(ctx context.Context) ([]Visitor, error)
	SetBlocked(ctx context.Context, id string, blocked bool) error
	CreateSession(ctx context.Context, value Session) error
	FindSession(ctx context.Context, tokenHash string) (Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteSessionsOf(ctx context.Context, visitorID string) error
}

// ErrUnauthenticated means there is no valid visitor session.
var ErrUnauthenticated = errors.New("no visitor session")

// ErrBlocked is returned when a blocked visitor tries to sign in.
var ErrBlocked = errors.New("visitor is blocked")

// Service is the only way to create a visitor session or to read one.
type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository, now: func() time.Time { return time.Now().UTC() }}
}

// SignIn stores the visitor behind a profile and opens a session. It returns
// the cookie value, which the caller sets and never logs. A blocked visitor
// gets no session.
func (s *Service) SignIn(ctx context.Context, profile Profile) (string, Visitor, error) {
	login := strings.TrimSpace(profile.Login)
	if profile.Provider != ProviderGitHub || profile.ProviderID <= 0 || login == "" || len(login) > 100 {
		return "", Visitor{}, domain.ErrInvalid
	}

	now := s.now()
	providerID := strconv.FormatInt(profile.ProviderID, 10)

	stored, err := s.repository.Upsert(ctx, Visitor{
		ID: uuid.NewV7().String(), Provider: profile.Provider, ProviderID: providerID, Login: login,
		AvatarURL: avatarBase + providerID + "?v=4", CreatedAt: now, LastSeenAt: now,
	})
	if err != nil {
		return "", Visitor{}, err
	}

	if stored.Blocked {
		return "", stored, ErrBlocked
	}

	token, err := newToken()
	if err != nil {
		return "", Visitor{}, err
	}

	err = s.repository.CreateSession(ctx, Session{
		TokenHash: hashToken(token), VisitorID: stored.ID, CreatedAt: now, ExpiresAt: now.Add(SessionTTL),
	})
	if err != nil {
		return "", Visitor{}, err
	}

	return token, stored, nil
}

// Authenticate returns the visitor of a session cookie. An unknown, expired
// or blocked session is ErrUnauthenticated, whatever the reason.
func (s *Service) Authenticate(ctx context.Context, token string) (Visitor, error) {
	if token == "" || len(token) > 200 {
		return Visitor{}, ErrUnauthenticated
	}

	session, err := s.repository.FindSession(ctx, hashToken(token))
	if err != nil || !session.ExpiresAt.After(s.now()) {
		return Visitor{}, ErrUnauthenticated
	}

	value, err := s.repository.Get(ctx, session.VisitorID)
	if err != nil || value.Blocked {
		return Visitor{}, ErrUnauthenticated
	}

	return value, nil
}

// SignOut closes one session. An unknown cookie is not an error.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}

	return s.repository.DeleteSession(ctx, hashToken(token))
}

// List returns every visitor, for the owner.
func (s *Service) List(ctx context.Context) ([]Visitor, error) {
	return s.repository.List(ctx)
}

// SetBlocked blocks or unblocks a visitor. Blocking closes every session at
// once, so the visitor is out before its cookie would expire.
func (s *Service) SetBlocked(ctx context.Context, id string, blocked bool) (Visitor, error) {
	if _, err := s.repository.Get(ctx, id); err != nil {
		return Visitor{}, err
	}

	if err := s.repository.SetBlocked(ctx, id, blocked); err != nil {
		return Visitor{}, err
	}

	if blocked {
		if err := s.repository.DeleteSessionsOf(ctx, id); err != nil {
			return Visitor{}, err
		}
	}

	return s.repository.Get(ctx, id)
}

func newToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
