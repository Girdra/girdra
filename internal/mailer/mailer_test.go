package mailer

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type fakeTransport struct {
	message Message
	err     error
	calls   int
}

func (f *fakeTransport) Send(_ context.Context, message Message) error {
	f.calls++
	f.message = message

	return f.err
}

func validConfig() Config {
	return Config{
		Host:       "smtp.example.test",
		Port:       587,
		StartTLS:   true,
		From:       "Girdra <girdra@example.test>",
		Recipients: []string{"ops@example.test", "backup@example.test"},
		Timeout:    time.Second,
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
	}{
		{"missing host", func(c *Config) { c.Host = "" }},
		{"invalid port", func(c *Config) { c.Port = 70000 }},
		{"conflicting TLS modes", func(c *Config) { c.TLS = true }},
		{"missing recipient", func(c *Config) { c.Recipients = nil }},
		{"invalid sender", func(c *Config) { c.From = "not an address" }},
		{"credentials incomplete", func(c *Config) { c.Username = "operator" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := validConfig()
			test.change(&config)

			if err := config.Validate(); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("Validate() error = %v, want domain.ErrInvalid", err)
			}
		})
	}
}

func TestServiceSendsAlertThroughInjectedTransport(t *testing.T) {
	transport := &fakeTransport{}

	service, err := NewService(validConfig(), transport)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	err = service.SendAlert(
		context.Background(),
		Alert{
			Subject: "Migration blocked",
			Body:    "Correlated technical diagnostics.",
		},
	)
	if err != nil {
		t.Fatalf("SendAlert() error = %v", err)
	}

	if transport.calls != 1 {
		t.Fatalf("transport calls = %d, want 1", transport.calls)
	}

	if transport.message.From != "Girdra <girdra@example.test>" {
		t.Errorf("From = %q, want display address", transport.message.From)
	}

	if transport.message.EnvelopeFrom != "girdra@example.test" {
		t.Errorf(
			"EnvelopeFrom = %q, want bare address",
			transport.message.EnvelopeFrom,
		)
	}

	if got := strings.Join(transport.message.To, ","); got != "ops@example.test,backup@example.test" {
		t.Errorf("To = %q, want normalized addresses", got)
	}

	if transport.message.Subject != "Migration blocked" ||
		transport.message.Body == "" {
		t.Errorf("message = %#v, want alert content", transport.message)
	}
}

func TestServiceReturnsTransportErrorWithoutExposingPassword(t *testing.T) {
	secret := "smtp-password-that-must-not-leak"
	transport := &fakeTransport{err: errors.New("smtp unavailable")}
	config := validConfig()
	config.Username = "operator"
	config.Password = secret

	service, err := NewService(config, transport)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	err = service.SendAlert(
		context.Background(),
		Alert{Subject: "Failure", Body: "Non-sensitive details"},
	)
	if err == nil || !strings.Contains(err.Error(), "smtp unavailable") {
		t.Fatalf("SendAlert() error = %v, want transport error", err)
	}

	if strings.Contains(err.Error(), secret) {
		t.Fatalf("SendAlert() exposed SMTP password: %v", err)
	}
}

func TestServiceRejectsInvalidAlertBeforeTransport(t *testing.T) {
	transport := &fakeTransport{}

	service, err := NewService(validConfig(), transport)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	if err := service.SendAlert(
		context.Background(),
		Alert{Subject: "bad\r\nBcc: attacker@example.test", Body: "body"},
	); err == nil {
		t.Fatal("expected header injection to be rejected")
	}

	if transport.calls != 0 {
		t.Fatal("transport was called for invalid alert")
	}
}

func TestServiceHonorsCanceledContext(t *testing.T) {
	transport := &fakeTransport{}

	service, err := NewService(validConfig(), transport)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := service.SendAlert(ctx, Alert{Subject: "Subject", Body: "Body"}); !errors.Is(
		err,
		context.Canceled,
	) {
		t.Fatalf("SendAlert() error = %v, want context.Canceled", err)
	}

	if transport.calls != 0 {
		t.Fatal("transport was called for canceled context")
	}
}

func TestEncodeMessageEncodesUnicodeSubject(t *testing.T) {
	encoded := encodeMessage(
		Message{
			From:    "girdra@example.test",
			To:      []string{"ops@example.test"},
			Subject: "Failure \u00e9",
			Body:    "Body",
		},
	)
	for _, want := range []string{"From: girdra@example.test\r\n", "To: ops@example.test\r\n", "Subject: =?UTF-8?", "Content-Type: text/plain; charset=UTF-8", "\r\n\r\nBody\r\n"} {
		if !strings.Contains(encoded, want) {
			t.Errorf("encoded message does not contain %q: %q", want, encoded)
		}
	}
}

func TestSpecialEmailWithMarkers(t *testing.T) {
	address := "ops+girdramarker@example.test"
	email := "ops <" + address + ">"

	parsed, err := mail.ParseAddress(email)
	if err != nil {
		t.Fatalf("parse mail %s: %v", email, err)
	}

	if parsed.Name != "ops" {
		t.Fatalf("parsed email name expected to be empty, got %q", parsed.Name)
	}

	if parsed.Address != address {
		t.Fatalf(
			"Parsed email address expected to be '%s', got %s",
			email,
			parsed.Address,
		)
	}
}
