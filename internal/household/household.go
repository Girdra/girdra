// Package household manages the people of a household: the owner, who is the
// configured Google account, and the members they invite by e-mail.
//
// An invited member signs in with Google using the invited address. The
// member document keeps the role, the access to finances and the profile
// (name and picture) read from the Google OIDC token at each sign-in. Revoking
// a member archives the document and ends their sessions.
package household

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/ownerscope"
)

// Status tells whether an invited member signed in at least once.
type Status string

const (
	StatusInvited Status = "invited"
	StatusActive  Status = "active"
)

const (
	maxEmailLength = 254
	lookupTTL      = 5 * time.Second
)

// ErrOwnerEmail rejects an invitation of the owner's own address.
var ErrOwnerEmail = fmt.Errorf("%w: le propriétaire fait déjà partie du foyer", domain.ErrInvalid)

// ErrNotInvited means that a Google identity is not a member of the household.
var ErrNotInvited = actor.ErrNotInvited

// Member is a person invited in the household.
type Member struct {
	ID                       string
	OwnerID                  string
	Email                    string
	Name                     string
	Picture                  string
	Role                     actor.Role
	Apps                     []string
	ApplicationRoleOverrides map[string]string
	Status                   Status
	InvitedBy                string
	InvitedAt                time.Time
	AcceptedAt               *time.Time
	LastLoginAt              *time.Time
	Version                  uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Actor returns the request actor of an active member.
func (m Member) Actor() actor.Actor {
	return actor.Actor{
		Email: m.Email, MemberID: m.ID, Name: m.Name, Picture: m.Picture,
		Role:                     m.Role,
		Apps:                     append([]string(nil), m.Apps...),
		ApplicationRoleOverrides: cloneRoleOverrides(m.ApplicationRoleOverrides),
	}
}

// Repository persists members. Update is a compare-and-set on Version and
// increments it.
type Repository interface {
	Create(context.Context, Member) error
	Get(ctx context.Context, ownerID, id string) (Member, error)
	FindByEmail(ctx context.Context, ownerID, email string) (Member, error)
	List(ctx context.Context, ownerID string) ([]Member, error)
	Update(ctx context.Context, value Member, expectedVersion uint64) (Member, error)
}

// SessionRevoker ends every session of an address.
type SessionRevoker interface {
	RevokeAll(ctx context.Context, email string, at time.Time) error
}

// ApplicationSessionRevoker revokes OIDC sessions no longer covered by a
// member's application grants.
type ApplicationSessionRevoker interface {
	RevokeApplication(context.Context, string, string, time.Time) error
}

// InvitationMailer sends the invitation e-mail. It returns ErrMailUnavailable
// when no SMTP server is configured.
type InvitationMailer interface {
	SendInvitation(ctx context.Context, invitation Invitation) error
}

// ErrMailUnavailable means that the invitation was saved but not e-mailed.
var ErrMailUnavailable = errors.New("invitation e-mail unavailable")

// Invitation is the content of an invitation e-mail.
type Invitation struct {
	To        string
	InvitedBy string
	Role      actor.Role
	Link      string
}

// Clock returns the current time.
type Clock func() time.Time

// Service is the single write path of household members.
type Service struct {
	repository  Repository
	sessions    SessionRevoker
	appSessions ApplicationSessionRevoker
	mailer      InvitationMailer
	now         Clock

	mu    sync.Mutex
	cache map[string]cachedMember
}

type cachedMember struct {
	member  Member
	err     error
	expires time.Time
}

// NewService builds the service. sessions and mailer may be nil.
func NewService(repository Repository, sessions SessionRevoker, mailer InvitationMailer) *Service {
	return &Service{
		repository: repository, sessions: sessions, mailer: mailer,
		now: func() time.Time { return time.Now().UTC() }, cache: map[string]cachedMember{},
	}
}

// WithClock replaces the clock, for tests.
func (s *Service) WithClock(clock Clock) *Service {
	s.now = clock

	return s
}

// WithApplicationSessions wires the OIDC session revoker.
func (s *Service) WithApplicationSessions(revoker ApplicationSessionRevoker) *Service {
	s.appSessions = revoker

	return s
}

// NormalizeEmail lowercases and validates an address.
func NormalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if email == "" || len(email) > maxEmailLength || strings.ContainsAny(email, " \r\n<>") {
		return "", fmt.Errorf("%w: adresse e-mail invalide", domain.ErrInvalid)
	}

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", fmt.Errorf("%w: adresse e-mail invalide", domain.ErrInvalid)
	}

	return email, nil
}

// InviteInput describes an invitation.
type InviteInput struct {
	Email string
	Role  actor.Role
	// Link is the address of Girdra sent in the e-mail.
	Link string
}

// InviteResult tells whether the invitation e-mail left.
type InviteResult struct {
	Member     Member
	MailSent   bool
	MailDetail string
}

func requireAdmin(ctx context.Context) (string, actor.Actor, error) {
	owner, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return "", actor.Actor{}, err
	}

	current, ok := actor.From(ctx)
	if !ok || !current.IsAdmin() {
		return "", actor.Actor{}, domain.ErrForbidden
	}

	return owner, current, nil
}

// Invite creates (or re-opens a revoked) invitation and e-mails it.
func (s *Service) Invite(ctx context.Context, input InviteInput) (InviteResult, error) {
	owner, current, err := requireAdmin(ctx)
	if err != nil {
		return InviteResult{}, err
	}

	email, err := NormalizeEmail(input.Email)
	if err != nil {
		return InviteResult{}, err
	}

	if email == strings.ToLower(owner) {
		return InviteResult{}, ErrOwnerEmail
	}

	if !actor.ValidInvitableRole(input.Role) {
		return InviteResult{}, fmt.Errorf("%w: rôle inconnu", domain.ErrInvalid)
	}

	now := s.now()

	member, err := s.repository.FindByEmail(ctx, owner, email)

	switch {
	case err == nil && !member.IsArchived():
		return InviteResult{}, fmt.Errorf("%w: cette adresse fait déjà partie du foyer", domain.ErrConflict)
	case err == nil:
		version := member.Version
		member.ArchivedAt = nil
		member.Role = input.Role
		member.Apps = []string{}
		member.Status, member.InvitedBy, member.InvitedAt = StatusInvited, current.Email, now
		member.AcceptedAt, member.UpdatedAt = nil, now

		member, err = s.repository.Update(ctx, member, version)
		if err != nil {
			return InviteResult{}, err
		}
	case errors.Is(err, domain.ErrNotFound):
		member = Member{
			ID: uuid.NewV7().String(), OwnerID: owner, Email: email, Role: input.Role,
			Apps:   []string{},
			Status: StatusInvited, InvitedBy: current.Email,
			InvitedAt: now, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err = s.repository.Create(ctx, member); err != nil {
			return InviteResult{}, err
		}
	default:
		return InviteResult{}, err
	}

	s.forget(owner, email)

	result := InviteResult{Member: member}

	if s.mailer == nil {
		result.MailDetail = "Aucun serveur d’envoi d’e-mails n’est configuré."

		return result, nil
	}

	inviter := current.Name
	if inviter == "" {
		inviter = current.Email
	}

	mailErr := s.mailer.SendInvitation(ctx, Invitation{
		To: email, InvitedBy: inviter, Role: member.Role, Link: input.Link,
	})

	switch {
	case mailErr == nil:
		result.MailSent = true
	case errors.Is(mailErr, ErrMailUnavailable):
		result.MailDetail = "Aucun serveur d’envoi d’e-mails n’est configuré."
	default:
		result.MailDetail = "L’e-mail d’invitation n’a pas pu partir."
	}

	return result, nil
}

// List returns the members of the household, revoked ones last.
func (s *Service) List(ctx context.Context) ([]Member, error) {
	owner, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return nil, err
	}

	return s.repository.List(ctx, owner)
}

// IsApplicationRoleInUse reports whether an active member explicitly overrides
// an application to the given role.
func (s *Service) IsApplicationRoleInUse(
	ctx context.Context,
	applicationKey, role string,
) (bool, error) {
	members, err := s.List(ctx)
	if err != nil {
		return false, err
	}

	for _, member := range members {
		if !member.IsArchived() && member.ApplicationRoleOverrides[applicationKey] == role {
			if _, overridden := member.ApplicationRoleOverrides[applicationKey]; overridden {
				return true, nil
			}
		}
	}

	return false, nil
}

// Get returns one member of the household.
func (s *Service) Get(ctx context.Context, id string) (Member, error) {
	owner, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return Member{}, err
	}

	return s.repository.Get(ctx, owner, id)
}

// UpdateInput changes the role or the access to finances of a member.
type UpdateInput struct {
	ID                       string
	Role                     actor.Role
	Apps                     []string
	ApplicationRoleOverrides map[string]string
	Version                  uint64
}

// Update changes the role or the access to finances of a member.
func (s *Service) Update(ctx context.Context, input UpdateInput) (Member, error) {
	owner, _, err := requireAdmin(ctx)
	if err != nil {
		return Member{}, err
	}

	if !actor.ValidInvitableRole(input.Role) {
		return Member{}, fmt.Errorf("%w: rôle inconnu", domain.ErrInvalid)
	}

	member, err := s.repository.Get(ctx, owner, input.ID)
	if err != nil {
		return Member{}, err
	}

	if member.IsArchived() {
		return Member{}, domain.ErrArchived
	}

	if member.Role == actor.RoleOwner {
		return Member{}, fmt.Errorf("%w: le rôle du propriétaire ne change pas", domain.ErrInvalid)
	}

	if member.Version != input.Version {
		return Member{}, domain.ErrConflict
	}

	var removedApps []string
	if input.Apps != nil {
		removedApps = removedApplicationKeys(member.Apps, input.Apps)
	}

	member.Role, member.UpdatedAt = input.Role, s.now()
	if input.Apps != nil {
		member.Apps = append([]string{}, input.Apps...)
	}

	if input.ApplicationRoleOverrides != nil {
		member.ApplicationRoleOverrides = cloneRoleOverrides(input.ApplicationRoleOverrides)
	}

	updated, err := s.repository.Update(ctx, member, input.Version)
	if err == nil {
		s.forget(owner, member.Email)

		if s.appSessions != nil {
			for _, key := range removedApps {
				if err = s.appSessions.RevokeApplication(ctx, member.Email, key, s.now()); err != nil {
					return updated, err
				}
			}
		}
	}

	return updated, err
}

func cloneRoleOverrides(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}

	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}

	return result
}

// Revoke archives a member and ends their sessions.
func (s *Service) Revoke(ctx context.Context, id string, version uint64) (Member, error) {
	owner, current, err := requireAdmin(ctx)
	if err != nil {
		return Member{}, err
	}

	member, err := s.repository.Get(ctx, owner, id)
	if err != nil {
		return Member{}, err
	}

	if member.Email == current.Email || member.Role == actor.RoleOwner {
		return Member{}, fmt.Errorf("%w: impossible de retirer cet accès", domain.ErrInvalid)
	}

	if member.Version != version {
		return Member{}, domain.ErrConflict
	}

	now := s.now()
	if err = member.ArchiveAt(now); err != nil {
		return Member{}, err
	}

	member.UpdatedAt = now

	updated, err := s.repository.Update(ctx, member, version)
	if err != nil {
		return Member{}, err
	}

	s.forget(owner, member.Email)

	if s.sessions != nil {
		if err = s.sessions.RevokeAll(ctx, member.Email, now); err != nil {
			return updated, err
		}
	}

	if s.appSessions != nil {
		for _, key := range member.Apps {
			if err = s.appSessions.RevokeApplication(ctx, member.Email, key, now); err != nil {
				return updated, err
			}
		}
	}

	return updated, nil
}

func removedApplicationKeys(before, after []string) []string {
	allowed := make(map[string]bool, len(after))
	for _, key := range after {
		allowed[key] = true
	}

	removed := make([]string, 0)

	for _, key := range before {
		if !allowed[key] {
			removed = append(removed, key)
		}
	}

	return removed
}

// Admit records the Google sign-in of an invited address. It refreshes the
// name and picture from the OIDC token and marks the invitation accepted.
func (s *Service) Admit(ctx context.Context, owner, email, name, picture string) (actor.Actor, error) {
	owner = strings.ToLower(strings.TrimSpace(owner))
	email = strings.ToLower(strings.TrimSpace(email))

	for range 3 {
		member, err := s.repository.FindByEmail(ctx, owner, email)
		if errors.Is(err, domain.ErrNotFound) ||
			(err == nil && (member.IsArchived() || member.Role == actor.RoleOwner)) {
			return actor.Actor{}, ErrNotInvited
		}

		if err != nil {
			return actor.Actor{}, err
		}

		now := s.now()
		version := member.Version
		member.Name, member.Picture = strings.TrimSpace(name), strings.TrimSpace(picture)
		member.LastLoginAt, member.UpdatedAt = &now, now

		if member.Status != StatusActive {
			member.Status, member.AcceptedAt = StatusActive, &now
		}

		member, err = s.repository.Update(ctx, member, version)
		if errors.Is(err, domain.ErrConflict) {
			continue
		}

		if err != nil {
			return actor.Actor{}, err
		}

		s.forget(owner, email)

		return member.Actor(), nil
	}

	return actor.Actor{}, domain.ErrConflict
}

// RecordOwner keeps the owner's name and picture from the Google OIDC token,
// so that members see the owner's avatar. The owner document is created on
// the owner's first sign-in and can never be revoked or changed.
func (s *Service) RecordOwner(ctx context.Context, owner, name, picture string) error {
	owner = strings.ToLower(strings.TrimSpace(owner))
	now := s.now()

	for range 3 {
		member, err := s.repository.FindByEmail(ctx, owner, owner)
		if errors.Is(err, domain.ErrNotFound) {
			err = s.repository.Create(ctx, Member{
				ID: uuid.NewV7().String(), OwnerID: owner, Email: owner, Name: strings.TrimSpace(name),
				Picture: strings.TrimSpace(picture), Role: actor.RoleOwner,
				Status: StatusActive, InvitedAt: now, AcceptedAt: &now, LastLoginAt: &now, Version: 1,
				CreatedAt: now, UpdatedAt: now,
			})
			if errors.Is(err, domain.ErrConflict) {
				continue
			}

			return err
		}

		if err != nil {
			return err
		}

		version := member.Version
		member.Name, member.Picture = strings.TrimSpace(name), strings.TrimSpace(picture)
		member.Role, member.Status, member.ArchivedAt = actor.RoleOwner, StatusActive, nil
		member.LastLoginAt, member.UpdatedAt = &now, now

		_, err = s.repository.Update(ctx, member, version)
		if errors.Is(err, domain.ErrConflict) {
			continue
		}

		return err
	}

	return domain.ErrConflict
}

// Lookup returns the actor of an active member. Results are kept a few
// seconds so that each API request does not read the database.
func (s *Service) Lookup(ctx context.Context, owner, email string) (actor.Actor, error) {
	owner = strings.ToLower(strings.TrimSpace(owner))
	email = strings.ToLower(strings.TrimSpace(email))
	key := owner + "\x00" + email
	now := s.now()

	s.mu.Lock()
	cached, ok := s.cache[key]
	s.mu.Unlock()

	if !ok || now.After(cached.expires) {
		member, err := s.repository.FindByEmail(ctx, owner, email)
		if err == nil && (member.IsArchived() || member.Role == actor.RoleOwner) {
			err = ErrNotInvited
		}

		if errors.Is(err, domain.ErrNotFound) {
			err = ErrNotInvited
		}

		if err != nil && !errors.Is(err, ErrNotInvited) {
			return actor.Actor{}, err
		}

		cached = cachedMember{member: member, err: err, expires: now.Add(lookupTTL)}

		s.mu.Lock()
		s.cache[key] = cached
		s.mu.Unlock()
	}

	if cached.err != nil {
		return actor.Actor{}, cached.err
	}

	return cached.member.Actor(), nil
}

func (s *Service) forget(owner, email string) {
	s.mu.Lock()
	delete(s.cache, strings.ToLower(owner)+"\x00"+strings.ToLower(email))
	s.mu.Unlock()
}
