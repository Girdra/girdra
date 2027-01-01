package household_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/ownerscope"
)

const origin = "https://girdra.example"

type recoveryMailer struct {
	mailer

	recoveries []string
}

func (m *recoveryMailer) SendRecoveryLink(_ context.Context, email, link string, _ time.Time) error {
	m.recoveries = append(m.recoveries, email+" "+link)

	return nil
}

func linkFixture(t *testing.T, mails household.InvitationMailer) (*household.Service, *account.Service) {
	t.Helper()

	accounts, err := account.NewService(accounttest.NewRepository(), domain.UTCClock{})
	if err != nil {
		t.Fatal(err)
	}

	return household.NewService(newMemoryRepository(), &revoker{}, mails).WithPasswordLinks(accounts), accounts
}

func adminContext() context.Context {
	return actor.With(
		ownerscope.WithOwner(context.Background(), owner),
		actor.Actor{Email: "admin@example.com", Role: actor.RoleAdmin},
	)
}

func linkToken(t *testing.T, link string) string {
	t.Helper()

	token, ok := strings.CutPrefix(link, origin+account.PasswordPath+"#")
	if !ok {
		t.Fatalf("link = %q", link)
	}

	return token
}

func invite(t *testing.T, service *household.Service) household.InviteResult {
	t.Helper()

	result, err := service.Invite(ownerContext(), household.InviteInput{
		Email: "a@example.com", Role: actor.RoleMember, Origin: origin,
	})
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func TestInvitationGivesAPasswordLinkWithoutMailServer(t *testing.T) {
	service, accounts := linkFixture(t, nil)

	result := invite(t, service)
	if result.MailSent || result.MailProblem == nil || result.LinkExpiresAt.IsZero() {
		t.Fatalf("result = %+v", result)
	}

	link, err := accounts.RedeemLink(t.Context(), linkToken(t, result.Link), "a long enough password")
	if err != nil || link.Email != "a@example.com" || link.Purpose != account.PurposeInvitation {
		t.Fatalf("link = %+v, %v", link, err)
	}
}

func TestInvitationMailHoldsThePasswordLink(t *testing.T) {
	mails := &recoveryMailer{}
	service, _ := linkFixture(t, mails)

	result := invite(t, service)
	if !result.MailSent || len(mails.sent) != 1 || mails.sent[0].Link != result.Link {
		t.Fatalf("result = %+v, mails = %+v", result, mails.sent)
	}

	message := household.InvitationMessage(mails.sent[0])
	if !strings.Contains(message.Body, result.Link) || !strings.Contains(message.Body, "works once") {
		t.Fatalf("body = %s", message.Body)
	}
}

func TestRevocationForgetsThePassword(t *testing.T) {
	service, accounts := linkFixture(t, nil)
	result := invite(t, service)
	token := linkToken(t, result.Link)

	if _, err := service.Revoke(ownerContext(), result.Member.ID, result.Member.Version); err != nil {
		t.Fatal(err)
	}

	if _, err := accounts.InspectLink(t.Context(), token); !errors.Is(err, account.ErrInvalidLink) {
		t.Fatalf("the link survived the revocation: %v", err)
	}

	if _, err := service.RenewLink(ownerContext(), result.Member.ID, origin); !errors.Is(err, domain.ErrArchived) {
		t.Fatalf("link of a revoked member: %v", err)
	}

	if err := accounts.SetPassword(t.Context(), "a@example.com", "a long enough password"); err != nil {
		t.Fatal(err)
	}

	invite(t, service)

	if configured, _ := accounts.HasPassword(t.Context(), "a@example.com"); configured {
		t.Fatal("a new invitation revived the old password")
	}
}

func TestRenewLink(t *testing.T) {
	mails := &recoveryMailer{}
	service, accounts := linkFixture(t, mails)
	result := invite(t, service)
	id := result.Member.ID

	renewed, err := service.RenewLink(adminContext(), id, origin)
	if err != nil || renewed.Link == result.Link || len(mails.sent) != 2 {
		t.Fatalf("renewed invitation = %+v, %v", renewed, err)
	}

	if _, err = accounts.InspectLink(t.Context(), linkToken(t, result.Link)); err == nil {
		t.Fatal("the first link is still valid")
	}

	if _, err = service.Admit(context.Background(), owner, "a@example.com", "", ""); err != nil {
		t.Fatal(err)
	}

	if _, err = service.RenewLink(adminContext(), id, origin); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("an administrator opened the account of an active member: %v", err)
	}

	recovery, err := service.RenewLink(ownerContext(), id, origin)
	if err != nil || !recovery.MailSent || len(mails.recoveries) != 1 {
		t.Fatalf("recovery = %+v, %v", recovery, err)
	}

	link, err := accounts.InspectLink(t.Context(), linkToken(t, recovery.Link))
	if err != nil || link.Purpose != account.PurposeRecovery {
		t.Fatalf("link = %+v, %v", link, err)
	}

	if err = service.RecordOwner(context.Background(), owner, "Owner", ""); err != nil {
		t.Fatal(err)
	}

	members, err := service.List(ownerContext())
	if err != nil {
		t.Fatal(err)
	}

	for _, member := range members {
		if member.Role != actor.RoleOwner {
			continue
		}

		if _, err = service.RenewLink(adminContext(), member.ID, origin); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("link for the owner: %v", err)
		}
	}
}

func TestLocalSignInKeepsTheKnownProfile(t *testing.T) {
	service, _ := linkFixture(t, nil)
	invite(t, service)

	if _, err := service.Admit(context.Background(), owner, "a@example.com", "Camille", "https://pic"); err != nil {
		t.Fatal(err)
	}

	person, err := service.Admit(context.Background(), owner, "a@example.com", "", "")
	if err != nil || person.Name != "Camille" || person.Picture != "https://pic" {
		t.Fatalf("person = %+v, %v", person, err)
	}
}
