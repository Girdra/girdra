package account_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/domain"
	"golang.org/x/crypto/argon2"
)

const (
	email    = "owner@example.com"
	password = "a long enough password"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newService(t *testing.T) (*account.Service, *accounttest.Repository, *clock) {
	t.Helper()

	repository := accounttest.NewRepository()
	now := &clock{now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}

	service, err := account.NewService(repository, now)
	if err != nil {
		t.Fatal(err)
	}

	return service, repository, now
}

func TestCreateThenAuthenticate(t *testing.T) {
	service, repository, _ := newService(t)
	ctx := t.Context()

	if err := service.Create(ctx, " Owner@Example.com ", password); err != nil {
		t.Fatal(err)
	}

	stored, err := repository.Get(ctx, email)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(stored.PasswordHash, "$argon2id$v=19$m=19456,t=2,p=1$") ||
		strings.Contains(stored.PasswordHash, password) {
		t.Fatalf("hash = %q", stored.PasswordHash)
	}

	if err = service.Authenticate(ctx, "OWNER@example.com", password); err != nil {
		t.Fatalf("right password: %v", err)
	}

	for name, attempt := range map[string][2]string{
		"wrong password":    {email, password + "!"},
		"empty password":    {email, ""},
		"unknown account":   {"other@example.com", password},
		"oversize password": {email, strings.Repeat("a", 5000)},
	} {
		if err = service.Authenticate(ctx, attempt[0], attempt[1]); !errors.Is(err, account.ErrInvalidCredentials) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if err = service.Create(ctx, email, password); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second creation: %v", err)
	}
}

func TestCreateRefusesInvalidInput(t *testing.T) {
	service, _, _ := newService(t)

	for name, input := range map[string][2]string{
		"address":         {"not an address", password},
		"display name":    {"Owner <owner@example.com>", password},
		"short password":  {email, "eleven char"},
		"long password":   {email, strings.Repeat("\u00e9", 257)},
		"same as address": {email, "OWNER@example.com"},
		"invalid UTF-8":   {email, "a long enough \xff\xfe password"},
	} {
		if err := service.Create(t.Context(), input[0], input[1]); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAuthenticateUpgradesOldParameters(t *testing.T) {
	service, repository, now := newService(t)
	ctx := t.Context()
	salt := []byte("0123456789abcdef")
	old := fmt.Sprintf(
		"$argon2id$v=19$m=8192,t=1,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(password), salt, 1, 8192, 1, 32)),
	)

	if err := repository.SetPassword(ctx, email, old, now.now); err != nil {
		t.Fatal(err)
	}

	if err := service.Authenticate(ctx, email, "not the password"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatal(err)
	}

	if stored, _ := repository.Get(ctx, email); stored.PasswordHash != old {
		t.Fatal("a wrong password changed the hash")
	}

	for range 2 {
		if err := service.Authenticate(ctx, email, password); err != nil {
			t.Fatal(err)
		}
	}

	if stored, _ := repository.Get(ctx, email); !strings.Contains(stored.PasswordHash, "m=19456,t=2,p=1") {
		t.Fatalf("hash = %q", stored.PasswordHash)
	}
}

func TestAuthenticateFailsOnMalformedHash(t *testing.T) {
	service, repository, now := newService(t)

	for _, hash := range []string{
		"", "plain", "$argon2i$v=19$m=19456,t=2,p=1$AAAA$AAAA",
		"$argon2id$v=19$m=999999999,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$" + strings.Repeat("A", 43),
	} {
		if err := repository.SetPassword(t.Context(), email, hash, now.now); err != nil {
			t.Fatal(err)
		}

		err := service.Authenticate(t.Context(), email, password)
		if err == nil || errors.Is(err, account.ErrInvalidCredentials) {
			t.Errorf("hash %q: %v", hash, err)
		}
	}
}

func TestLinkIsSingleUseAndStoredHashed(t *testing.T) {
	service, repository, now := newService(t)
	ctx := t.Context()

	issued, err := service.IssueLink(ctx, email, account.PurposeInvitation, account.InvitationTTL)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = repository.FindLink(ctx, issued.Token, now.now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("the clear token is stored")
	}

	if url := issued.URL("https://girdra.example/"); url != "https://girdra.example/set-password#"+issued.Token {
		t.Fatalf("url = %q", url)
	}

	link, err := service.InspectLink(ctx, issued.Token)
	if err != nil || link.Email != email || link.Purpose != account.PurposeInvitation {
		t.Fatalf("link = %+v, %v", link, err)
	}

	if _, err = service.RedeemLink(ctx, issued.Token, "short"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("short password: %v", err)
	}

	if _, err = service.RedeemLink(ctx, issued.Token, password); err != nil {
		t.Fatalf("a refused password must not consume the link: %v", err)
	}

	if err = service.Authenticate(ctx, email, password); err != nil {
		t.Fatal(err)
	}

	if _, err = service.RedeemLink(ctx, issued.Token, password+"2"); !errors.Is(err, account.ErrInvalidLink) {
		t.Fatalf("second use: %v", err)
	}

	for _, token := range []string{"", "abc", strings.Repeat("A", 43)} {
		if _, err = service.InspectLink(ctx, token); !errors.Is(err, account.ErrInvalidLink) {
			t.Errorf("token %q: %v", token, err)
		}
	}
}

func TestLinksExpireAndReplaceEachOther(t *testing.T) {
	service, _, now := newService(t)
	ctx := t.Context()

	issue := func() string {
		issued, err := service.IssueLink(ctx, email, account.PurposeRecovery, account.RecoveryTTL)
		if err != nil {
			t.Fatal(err)
		}

		return issued.Token
	}
	valid := func(token string) bool {
		_, err := service.InspectLink(ctx, token)

		return err == nil
	}

	first := issue()
	second := issue()

	if valid(first) || !valid(second) {
		t.Fatal("a new link must replace the previous one")
	}

	requested, err := service.IssueRequestedLink(ctx, email)
	if err != nil {
		t.Fatal(err)
	}

	if !valid(second) || !valid(requested.Token) {
		t.Fatal("a link asked by a stranger must not cancel the others")
	}

	if err = service.SetPassword(ctx, email, password); err != nil {
		t.Fatal(err)
	}

	if valid(second) || valid(requested.Token) {
		t.Fatal("a new password must cancel the pending links")
	}

	expired := issue()
	now.now = now.now.Add(account.RecoveryTTL)

	if valid(expired) {
		t.Fatal("the link did not expire")
	}
}

func TestForgetRemovesPasswordAndLinks(t *testing.T) {
	service, _, _ := newService(t)
	ctx := t.Context()

	if err := service.Create(ctx, email, password); err != nil {
		t.Fatal(err)
	}

	issued, err := service.IssueLink(ctx, email, account.PurposeRecovery, account.RecoveryTTL)
	if err != nil {
		t.Fatal(err)
	}

	if err = service.Forget(ctx, email); err != nil {
		t.Fatal(err)
	}

	configured, err := service.HasPassword(ctx, email)
	if err != nil || configured {
		t.Fatalf("configured = %v, %v", configured, err)
	}

	if _, err = service.InspectLink(ctx, issued.Token); !errors.Is(err, account.ErrInvalidLink) {
		t.Fatal(err)
	}
}

func TestAuthenticateStopsWithItsRequest(t *testing.T) {
	service, _, _ := newService(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// One of several tries meets the cancellation: a free slot may win too.
	for range 50 {
		if err := service.Authenticate(ctx, email, "x"); errors.Is(err, context.Canceled) {
			return
		}
	}

	t.Fatal("a cancelled request kept hashing")
}

func TestLimiter(t *testing.T) {
	now := &clock{now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	limiter := account.NewLimiter(2, time.Minute, now.Now)

	take := func(key string) bool {
		allowed, _ := limiter.Take(key)

		return allowed
	}

	for attempt, want := range []bool{true, true, false} {
		if take("a") != want {
			t.Fatalf("attempt %d: want allowed = %v", attempt+1, want)
		}
	}

	if !take("b") {
		t.Fatal("keys must not share a budget")
	}

	now.now = now.now.Add(20 * time.Second)

	if _, retry := limiter.Take("a"); retry != 40*time.Second {
		t.Fatalf("retry = %v", retry)
	}

	limiter.Refund("a")

	if !take("a") || take("a") {
		t.Fatal("a refund gives one attempt back")
	}

	limiter.Reset("a")

	if !take("a") {
		t.Fatal("a reset key starts again")
	}

	_ = take("a")
	now.now = now.now.Add(time.Minute)

	if !take("a") {
		t.Fatal("refusals must end with the window")
	}

	for i := range 10_000 {
		if !take(fmt.Sprintf("flood-%d", i)) {
			t.Fatal("a flood of keys must not refuse new ones")
		}
	}
}
