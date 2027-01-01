// Package account keeps the local sign-in of the people of a household: one
// password per e-mail address, and the single-use links that set it.
//
// An account only proves who someone is. It grants nothing by itself: callers
// must check that the address is the owner's or an invited member's.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// Purpose tells why a password link was made.
type Purpose string

const (
	// PurposeInvitation lets an invited member choose a first password.
	PurposeInvitation Purpose = "invitation"
	// PurposeRecovery replaces a lost password.
	PurposeRecovery Purpose = "recovery"
)

const (
	// InvitationTTL is long enough for someone who has not started yet.
	InvitationTTL = 7 * 24 * time.Hour
	// RecoveryTTL applies to links used at once: local command and e-mail.
	RecoveryTTL = time.Hour
	// HandedRecoveryTTL applies to recovery links passed on by the owner.
	HandedRecoveryTTL = 24 * time.Hour

	// PasswordPath is the page that reads a link. The token follows in the URL
	// fragment, which browsers never send to a server or in a Referer header.
	PasswordPath = "/set-password" //nolint:gosec // G101: a page address, not a secret.

	tokenLength    = 32
	maxEmailLength = 254
)

var (
	// ErrInvalidCredentials never says whether the account exists.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidLink covers unknown, used and expired links alike.
	ErrInvalidLink = errors.New("invalid or expired password link")
)

// Account is the local sign-in of one address.
type Account struct {
	Email             string
	PasswordHash      string
	PasswordChangedAt time.Time
	CreatedAt         time.Time
}

// Link is a stored password link: only the hash of its token is kept.
type Link struct {
	TokenHash string
	Email     string
	Purpose   Purpose
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Repository persists accounts and links. Addresses are already normalized.
type Repository interface {
	Get(ctx context.Context, email string) (Account, error)
	// Create fails with domain.ErrConflict when the address has an account.
	Create(ctx context.Context, value Account) error
	// ReplacePasswordHash changes the hash if it is still previous.
	ReplacePasswordHash(ctx context.Context, email, previous, next string) error
	// SetPassword creates or updates the account and drops its pending links.
	SetPassword(ctx context.Context, email, hash string, at time.Time) error
	// Delete removes the account and its pending links.
	Delete(ctx context.Context, email string) error

	// CreateLink stores a link; replace drops the earlier links of the address.
	CreateLink(ctx context.Context, value Link, replace bool) error
	FindLink(ctx context.Context, tokenHash string, now time.Time) (Link, error)
	// RedeemLink atomically consumes a valid link and sets the password of its
	// address. It returns domain.ErrNotFound when the link is no longer valid.
	RedeemLink(ctx context.Context, tokenHash, passwordHash string, now time.Time) (Link, error)
}

// Service is the single write path of local accounts.
type Service struct {
	repository Repository
	clock      domain.Clock
	hasher     *hasher
	// decoy is verified for unknown addresses, so that they cost as much as
	// the known ones.
	decoy string
}

// NewService builds the service.
func NewService(repository Repository, clock domain.Clock) (*Service, error) {
	h := newHasher()

	token, _, err := newToken()
	if err != nil {
		return nil, err
	}

	decoy, err := h.hash(context.Background(), token)
	if err != nil {
		return nil, err
	}

	return &Service{repository: repository, clock: clock, hasher: h, decoy: decoy}, nil
}

// NormalizeEmail is the key of an account.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Create opens the account of an address that has none, for the first
// installation. It fails with domain.ErrConflict when one already exists.
func (s *Service) Create(ctx context.Context, email, password string) error {
	email = NormalizeEmail(email)

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > maxEmailLength {
		return message.EmailInvalid.As(domain.ErrInvalid)
	}

	if err = ValidatePassword(email, password); err != nil {
		return err
	}

	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return err
	}

	now := s.clock.Now().UTC()

	return s.repository.Create(ctx, Account{
		Email: email, PasswordHash: hash, PasswordChangedAt: now, CreatedAt: now,
	})
}

// HasPassword reports whether the address can sign in with a password.
func (s *Service) HasPassword(ctx context.Context, email string) (bool, error) {
	_, err := s.repository.Get(ctx, NormalizeEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}

	return err == nil, err
}

// Authenticate checks a password. Unknown addresses do the same work and get
// the same error as wrong passwords.
func (s *Service) Authenticate(ctx context.Context, email, password string) error {
	email = NormalizeEmail(email)

	value, err := s.repository.Get(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}

	known := err == nil
	if !known {
		value.PasswordHash = s.decoy
	}

	if len(password) > MaxPasswordLength*4 {
		password = ""
	}

	matches, outdated, err := s.hasher.verify(ctx, password, value.PasswordHash)
	if err != nil {
		return err
	}

	if !known || !matches {
		return ErrInvalidCredentials
	}

	if outdated {
		// Best effort: the next sign-in tries again.
		if next, hashErr := s.hasher.hash(ctx, password); hashErr == nil {
			_ = s.repository.ReplacePasswordHash(ctx, email, value.PasswordHash, next)
		}
	}

	return nil
}

// SetPassword replaces the password of an address whose holder is already
// authenticated. The caller revokes the other sessions.
func (s *Service) SetPassword(ctx context.Context, email, password string) error {
	email = NormalizeEmail(email)
	if err := ValidatePassword(email, password); err != nil {
		return err
	}

	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return err
	}

	return s.repository.SetPassword(ctx, email, hash, s.clock.Now().UTC())
}

// Forget removes the password and the pending links of an address that lost
// its access.
func (s *Service) Forget(ctx context.Context, email string) error {
	return s.repository.Delete(ctx, NormalizeEmail(email))
}

// IssuedLink is a new link; Token is only known here.
type IssuedLink struct {
	Token     string
	ExpiresAt time.Time
}

// URL is the address of the link on an instance, for example
// https://girdra.example.
func (l IssuedLink) URL(origin string) string {
	return strings.TrimRight(origin, "/") + PasswordPath + "#" + l.Token
}

// IssueLink makes a link that replaces every earlier link of the address.
func (s *Service) IssueLink(
	ctx context.Context,
	email string,
	purpose Purpose,
	lifetime time.Duration,
) (IssuedLink, error) {
	return s.issueLink(ctx, email, purpose, lifetime, true)
}

// IssueRequestedLink makes a recovery link asked for by an anonymous visitor:
// it leaves the earlier links valid, otherwise anyone could cancel them.
func (s *Service) IssueRequestedLink(ctx context.Context, email string) (IssuedLink, error) {
	return s.issueLink(ctx, email, PurposeRecovery, RecoveryTTL, false)
}

func (s *Service) issueLink(
	ctx context.Context,
	email string,
	purpose Purpose,
	lifetime time.Duration,
	replace bool,
) (IssuedLink, error) {
	email = NormalizeEmail(email)
	if email == "" {
		return IssuedLink{}, message.EmailInvalid.As(domain.ErrInvalid)
	}

	token, hash, err := newToken()
	if err != nil {
		return IssuedLink{}, err
	}

	now := s.clock.Now().UTC()
	link := Link{
		TokenHash: hash, Email: email, Purpose: purpose, CreatedAt: now, ExpiresAt: now.Add(lifetime),
	}

	if err = s.repository.CreateLink(ctx, link, replace); err != nil {
		return IssuedLink{}, err
	}

	return IssuedLink{Token: token, ExpiresAt: link.ExpiresAt}, nil
}

// InspectLink reads a valid link without consuming it.
func (s *Service) InspectLink(ctx context.Context, token string) (Link, error) {
	hash, ok := hashToken(token)
	if !ok {
		return Link{}, ErrInvalidLink
	}

	link, err := s.repository.FindLink(ctx, hash, s.clock.Now().UTC())
	if errors.Is(err, domain.ErrNotFound) {
		return Link{}, ErrInvalidLink
	}

	return link, err
}

// RedeemLink consumes a link and sets the password of its address. A refused
// password leaves the link usable.
func (s *Service) RedeemLink(ctx context.Context, token, password string) (Link, error) {
	link, err := s.InspectLink(ctx, token)
	if err != nil {
		return Link{}, err
	}

	if err = ValidatePassword(link.Email, password); err != nil {
		return Link{}, err
	}

	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return Link{}, err
	}

	link, err = s.repository.RedeemLink(ctx, link.TokenHash, hash, s.clock.Now().UTC())
	if errors.Is(err, domain.ErrNotFound) {
		return Link{}, ErrInvalidLink
	}

	return link, err
}

func newToken() (token, hash string, err error) {
	raw := make([]byte, tokenLength)
	if _, err = rand.Read(raw); err != nil {
		return "", "", err
	}

	token = base64.RawURLEncoding.EncodeToString(raw)
	hash, _ = hashToken(token)

	return token, hash, nil
}

func hashToken(token string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenLength {
		return "", false
	}

	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:]), true
}
