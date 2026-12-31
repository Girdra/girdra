package household_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/household"
	"girdra.dev/girdra/internal/ownerscope"
)

const owner = "owner@example.com"

type memoryRepository struct {
	mu     sync.Mutex
	values map[string]household.Member
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{values: map[string]household.Member{}}
}

func (r *memoryRepository) Create(_ context.Context, value household.Member) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, existing := range r.values {
		if existing.OwnerID == value.OwnerID && existing.Email == value.Email {
			return domain.ErrConflict
		}
	}

	r.values[value.ID] = value

	return nil
}

func (r *memoryRepository) Get(_ context.Context, ownerID, id string) (household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[id]
	if !ok || value.OwnerID != ownerID {
		return household.Member{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *memoryRepository) FindByEmail(_ context.Context, ownerID, email string) (household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if value.OwnerID == ownerID && value.Email == email {
			return value, nil
		}
	}

	return household.Member{}, domain.ErrNotFound
}

func (r *memoryRepository) List(_ context.Context, ownerID string) ([]household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []household.Member{}

	for _, value := range r.values {
		if value.OwnerID == ownerID {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *memoryRepository) Update(
	_ context.Context,
	value household.Member,
	expected uint64,
) (household.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.values[value.ID]
	if !ok || current.Version != expected {
		return household.Member{}, domain.ErrConflict
	}

	value.Version = expected + 1
	r.values[value.ID] = value

	return value, nil
}

type revoker struct{ emails []string }

func (r *revoker) RevokeAll(_ context.Context, email string, _ time.Time) error {
	r.emails = append(r.emails, email)

	return nil
}

type applicationRevoker struct {
	values []string
}

func (r *applicationRevoker) RevokeApplication(
	_ context.Context,
	email, key string,
	_ time.Time,
) error {
	r.values = append(r.values, email+":"+key)

	return nil
}

type mailer struct {
	sent []household.Invitation
	err  error
}

func (m *mailer) SendInvitation(_ context.Context, invitation household.Invitation) error {
	if m.err != nil {
		return m.err
	}

	m.sent = append(m.sent, invitation)

	return nil
}

func ownerContext() context.Context {
	ctx := ownerscope.WithOwner(context.Background(), owner)

	return actor.With(ctx, actor.Owner(owner, "Alex", ""))
}

func TestInviteSendsMailAndAdmitActivates(t *testing.T) {
	repository, mails := newMemoryRepository(), &mailer{}
	service := household.NewService(repository, &revoker{}, mails)

	result, err := service.Invite(ownerContext(), household.InviteInput{
		Email: " Camille@Example.com ", Role: actor.RoleMember, Link: "https://girdra.test/connexion",
	})
	if err != nil {
		t.Fatal(err)
	}

	if !result.MailSent || len(mails.sent) != 1 || mails.sent[0].To != "camille@example.com" ||
		mails.sent[0].InvitedBy != "Alex" {
		t.Fatalf("invitation mail = %+v, result = %+v", mails.sent, result)
	}

	if result.Member.Status != household.StatusInvited {
		t.Fatalf("member = %+v", result.Member)
	}

	person, err := service.Admit(context.Background(), owner, "camille@example.com", "Camille", "https://pic")
	if err != nil {
		t.Fatal(err)
	}

	if person.Role != actor.RoleMember || person.Picture != "https://pic" {
		t.Fatalf("actor = %+v", person)
	}

	stored, _ := repository.FindByEmail(context.Background(), owner, "camille@example.com")
	if stored.Status != household.StatusActive || stored.AcceptedAt == nil || stored.Name != "Camille" {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestAdmitRefusesUnknownAndRevokedAddresses(t *testing.T) {
	repository, sessions := newMemoryRepository(), &revoker{}
	service := household.NewService(repository, sessions, nil)

	if _, err := service.Admit(context.Background(), owner, "stranger@example.com", "", ""); !errors.Is(
		err, household.ErrNotInvited,
	) {
		t.Fatalf("unknown address: %v", err)
	}

	result, err := service.Invite(ownerContext(), household.InviteInput{Email: "a@example.com", Role: actor.RoleReader})
	if err != nil {
		t.Fatal(err)
	}

	if result.MailSent || result.MailDetail == "" {
		t.Fatalf("without a mailer the invitation should explain why no e-mail left: %+v", result)
	}

	if _, err = service.Lookup(context.Background(), owner, "a@example.com"); err != nil {
		t.Fatalf("invited address should be known: %v", err)
	}

	if _, err = service.Revoke(ownerContext(), result.Member.ID, result.Member.Version); err != nil {
		t.Fatal(err)
	}

	if len(sessions.emails) != 1 || sessions.emails[0] != "a@example.com" {
		t.Fatalf("sessions revoked for %v", sessions.emails)
	}

	if _, err = service.Lookup(context.Background(), owner, "a@example.com"); !errors.Is(err, household.ErrNotInvited) {
		t.Fatalf("revoked member must be refused at once: %v", err)
	}

	if _, err = service.Admit(context.Background(), owner, "a@example.com", "", ""); !errors.Is(
		err, household.ErrNotInvited,
	) {
		t.Fatalf("revoked member must not sign in: %v", err)
	}
}

func TestInviteRules(t *testing.T) {
	service := household.NewService(newMemoryRepository(), nil, nil)

	cases := map[string]household.InviteInput{
		"owner address": {Email: owner, Role: actor.RoleMember},
		"bad address":   {Email: "not-an-address", Role: actor.RoleMember},
		"owner role":    {Email: "b@example.com", Role: actor.RoleOwner},
	}
	for name, input := range cases {
		if _, err := service.Invite(ownerContext(), input); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := service.Invite(
		ownerContext(),
		household.InviteInput{Email: "b@example.com", Role: actor.RoleAdmin},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Invite(
		ownerContext(),
		household.InviteInput{Email: "b@example.com", Role: actor.RoleAdmin},
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("second invitation: %v", err)
	}

	member := actor.With(
		ownerscope.WithOwner(context.Background(), owner),
		actor.Actor{Email: "b@example.com", Role: actor.RoleMember},
	)
	if _, err := service.Invite(
		member,
		household.InviteInput{Email: "c@example.com", Role: actor.RoleMember},
	); !errors.Is(
		err,
		domain.ErrForbidden,
	) {
		t.Fatalf("a member must not invite: %v", err)
	}
}

func TestRevokedMemberCanBeInvitedAgain(t *testing.T) {
	service := household.NewService(newMemoryRepository(), nil, nil)

	first, err := service.Invite(ownerContext(), household.InviteInput{Email: "d@example.com", Role: actor.RoleMember})
	if err != nil {
		t.Fatal(err)
	}

	revoked, err := service.Revoke(ownerContext(), first.Member.ID, first.Member.Version)
	if err != nil {
		t.Fatal(err)
	}

	again, err := service.Invite(ownerContext(), household.InviteInput{
		Email: "d@example.com", Role: actor.RoleReader,
	})
	if err != nil {
		t.Fatal(err)
	}

	if again.Member.ID != revoked.ID || again.Member.IsArchived() || again.Member.Role != actor.RoleReader {
		t.Fatalf("re-invited member = %+v", again.Member)
	}
}

func TestApplicationAccessPersistsOnMemberAndSurvivesUnrelatedUpdates(t *testing.T) {
	repository := newMemoryRepository()
	appSessions := &applicationRevoker{}
	service := household.NewService(repository, nil, nil).WithApplicationSessions(appSessions)

	invited, err := service.Invite(ownerContext(), household.InviteInput{
		Email: "member@example.com", Role: actor.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}

	granted, err := service.Update(ownerContext(), household.UpdateInput{
		ID: invited.Member.ID, Role: actor.RoleMember, Apps: []string{"chores"},
		ApplicationRoleOverrides: map[string]string{"chores": "operator"},
		Version:                  invited.Member.Version,
	})
	if err != nil {
		t.Fatal(err)
	}

	memberActor := granted.Actor()
	if len(granted.Apps) != 1 || granted.Apps[0] != "chores" ||
		len(memberActor.Apps) != 1 || memberActor.Apps[0] != "chores" ||
		memberActor.ApplicationRoleOverrides["chores"] != "operator" {
		t.Fatalf("member app access = %#v", granted.Apps)
	}

	if inUse, useErr := service.IsApplicationRoleInUse(ownerContext(), "chores", "operator"); useErr != nil || !inUse {
		t.Fatalf("role usage = %v, %v", inUse, useErr)
	}

	updated, err := service.Update(ownerContext(), household.UpdateInput{
		ID: granted.ID, Role: actor.RoleReader, Version: granted.Version,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(updated.Apps) != 1 || updated.Apps[0] != "chores" ||
		updated.ApplicationRoleOverrides["chores"] != "operator" {
		t.Fatalf("unrelated update lost app rights: %#v", updated.Apps)
	}

	removed, err := service.Update(ownerContext(), household.UpdateInput{
		ID: updated.ID, Role: actor.RoleReader, Apps: []string{},
		ApplicationRoleOverrides: map[string]string{}, Version: updated.Version,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(removed.Apps) != 0 || len(appSessions.values) != 1 ||
		appSessions.values[0] != "member@example.com:chores" ||
		len(removed.ApplicationRoleOverrides) != 0 {
		t.Fatalf("removed access=%#v revoked sessions=%#v", removed.Apps, appSessions.values)
	}

	grantedAgain, err := service.Update(ownerContext(), household.UpdateInput{
		ID: removed.ID, Role: actor.RoleReader, Apps: []string{"chores"}, Version: removed.Version,
	})
	if err != nil {
		t.Fatal(err)
	}

	revoked, err := service.Revoke(ownerContext(), grantedAgain.ID, grantedAgain.Version)
	if err != nil {
		t.Fatal(err)
	}

	if !revoked.IsArchived() || len(appSessions.values) != 2 ||
		appSessions.values[1] != "member@example.com:chores" {
		t.Fatalf("revoked member=%+v application sessions=%#v", revoked, appSessions.values)
	}
}

func TestOwnerProfileIsRecordedAndProtected(t *testing.T) {
	service := household.NewService(newMemoryRepository(), nil, nil)

	if err := service.RecordOwner(context.Background(), owner, "Alex", "https://owner"); err != nil {
		t.Fatal(err)
	}

	if err := service.RecordOwner(context.Background(), owner, "Alex R", "https://owner2"); err != nil {
		t.Fatal(err)
	}

	members, err := service.List(ownerContext())
	if err != nil || len(members) != 1 || members[0].Picture != "https://owner2" || members[0].Role != actor.RoleOwner {
		t.Fatalf("members = %+v, %v", members, err)
	}

	if _, err = service.Admit(context.Background(), owner, owner, "", ""); !errors.Is(err, household.ErrNotInvited) {
		t.Fatalf("the owner never goes through Admit: %v", err)
	}

	if _, err = service.Revoke(ownerContext(), members[0].ID, members[0].Version); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("owner revoke: %v", err)
	}

	if _, err = service.Update(ownerContext(), household.UpdateInput{
		ID: members[0].ID, Role: actor.RoleReader, Version: members[0].Version,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("owner update: %v", err)
	}
}

func TestMailFailureKeepsInvitation(t *testing.T) {
	service := household.NewService(newMemoryRepository(), nil, &mailer{err: household.ErrMailUnavailable})

	result, err := service.Invite(ownerContext(), household.InviteInput{Email: "e@example.com", Role: actor.RoleMember})
	if err != nil || result.MailSent || result.MailDetail == "" || result.Member.ID == "" {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

func TestInvitationMessageNamesRoleAndLink(t *testing.T) {
	message := household.InvitationMessage(household.Invitation{
		To: "f@example.com", InvitedBy: "Alex", Role: actor.RoleReader, Link: "https://girdra.test/connexion",
	})
	if message.Subject != "Alex vous invite dans son foyer Girdra" {
		t.Fatalf("subject = %q", message.Subject)
	}

	for _, part := range []string{"lecture seule", "https://girdra.test/connexion", "f@example.com", "connectez-vous"} {
		if !strings.Contains(message.Body, part) {
			t.Errorf("body lacks %q: %s", part, message.Body)
		}
	}
}
