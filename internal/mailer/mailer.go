// Package mailer provides validated SMTP alert delivery without persistence or logging.
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"girdra.dev/girdra/internal/domain"
)

const defaultTimeout = 10 * time.Second

// Config contains the SMTP settings required to deliver an alert.
// TLS enables implicit TLS (usually port 465); StartTLS enables explicit TLS
// upgrade (usually port 587). They are mutually exclusive.
type Config struct {
	Host       string
	Port       int
	TLS        bool
	StartTLS   bool
	From       string
	Recipients []string
	Username   string
	Password   string
	Timeout    time.Duration
}

// Validate checks configuration before it can be activated. Password is never
// included in validation errors.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" || strings.ContainsAny(c.Host, "\r\n") {
		return fmt.Errorf("%w: smtp host is required", domain.ErrInvalid)
	}

	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf(
			"%w: smtp port must be between 1 and 65535",
			domain.ErrInvalid,
		)
	}

	if c.TLS && c.StartTLS {
		return fmt.Errorf(
			"%w: TLS and STARTTLS cannot both be enabled",
			domain.ErrInvalid,
		)
	}

	if err := validateAddress(c.From, "smtp sender"); err != nil {
		return err
	}

	if len(c.Recipients) == 0 {
		return fmt.Errorf(
			"%w: at least one smtp recipient is required",
			domain.ErrInvalid,
		)
	}

	for _, recipient := range c.Recipients {
		if err := validateAddress(recipient, "smtp recipient"); err != nil {
			return err
		}
	}

	if (c.Username == "") != (c.Password == "") {
		return fmt.Errorf(
			"%w: smtp username and password must be provided together",
			domain.ErrInvalid,
		)
	}

	if c.Timeout < 0 {
		return fmt.Errorf(
			"%w: smtp timeout cannot be negative",
			domain.ErrInvalid,
		)
	}

	return nil
}

func validateAddress(value, field string) error {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("%w: %s is invalid", domain.ErrInvalid, field)
	}

	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address == "" {
		return fmt.Errorf("%w: %s is invalid", domain.ErrInvalid, field)
	}

	return nil
}

// Alert is the operator-facing content of an email alert.
type Alert struct {
	Subject string
	Body    string
}

func (a Alert) validate() error {
	if strings.TrimSpace(a.Subject) == "" ||
		strings.ContainsAny(a.Subject, "\r\n") {
		return fmt.Errorf(
			"%w: alert subject is required and must not contain newlines",
			domain.ErrInvalid,
		)
	}

	if strings.TrimSpace(a.Body) == "" {
		return fmt.Errorf("%w: alert body is required", domain.ErrInvalid)
	}

	return nil
}

// Message is the transport-neutral representation sent by Service.
type Message struct {
	// From is the display/header address, e.g. "Girdra <noreply@example.com>".
	From string
	// EnvelopeFrom is the SMTP MAIL FROM address. It must contain only the address.
	EnvelopeFrom string
	To           []string
	Subject      string
	Body         string
}

// Transport sends one already validated message. Implementations can be
// replaced in tests without opening a network connection.
type Transport interface {
	Send(context.Context, Message) error
}

// Sender is the public alert-delivery contract.
type Sender interface {
	SendAlert(context.Context, Alert) error
}

// Service sends alerts through a configured transport.
type Service struct {
	config    Config
	transport Transport
}

// NewService validates config and uses transport. A nil transport selects the
// built-in net/smtp transport.
func NewService(config Config, transport Transport) (*Service, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	if transport == nil {
		var err error

		transport, err = NewSMTPTransport(config)
		if err != nil {
			return nil, err
		}
	}

	return &Service{config: config, transport: transport}, nil
}

// SendAlert validates and sends an operator alert. It does not log or return
// the SMTP credentials.
func (s *Service) SendAlert(ctx context.Context, alert Alert) error {
	if s == nil || s.transport == nil {
		return errors.New("mailer service is not configured")
	}

	if err := alert.validate(); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	message := Message{
		From:         s.config.From,
		EnvelopeFrom: addressOnly(s.config.From),
		To:           addressesOnly(s.config.Recipients),
		Subject:      alert.Subject,
		Body:         alert.Body,
	}
	if err := s.transport.Send(ctx, message); err != nil {
		return fmt.Errorf("send alert ne pars pas: %w", err)
	}

	return nil
}

// SMTPTransport is the production transport based only on the standard
// library SMTP client.
type SMTPTransport struct {
	config Config
}

// NewSMTPTransport validates config before creating a transport.
func NewSMTPTransport(config Config) (*SMTPTransport, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &SMTPTransport{config: config}, nil
}

func (t *SMTPTransport) Send(ctx context.Context, message Message) error {
	if t == nil {
		return errors.New("smtp transport is not configured")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	timeout := t.config.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}

	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok &&
		contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}

	conn, err := t.dial(ctx, deadline)
	if err != nil {
		return fmt.Errorf("connect to smtp server: %w", err)
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(deadline)

	client, err := smtp.NewClient(conn, t.config.Host)
	if err != nil {
		return fmt.Errorf("create smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Hello("localhost"); err != nil {
		return fmt.Errorf("smtp hello: %w", err)
	}

	if t.config.StartTLS {
		if err := client.StartTLS(&tls.Config{ServerName: t.config.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start smtp TLS: %w", err)
		}
	}

	if t.config.Username != "" {
		auth := smtp.PlainAuth(
			"",
			t.config.Username,
			t.config.Password,
			t.config.Host,
		)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("authenticate with smtp server: %w", err)
		}
	}

	envelopeFrom := message.EnvelopeFrom
	if envelopeFrom == "" {
		envelopeFrom = addressOnly(message.From)
	}

	if err := client.Mail(envelopeFrom); err != nil {
		return fmt.Errorf("set smtp sender: %w", err)
	}

	for _, recipient := range message.To {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("set smtp recipient: %w", err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("open smtp message: %w", err)
	}

	if _, err := io.WriteString(writer, encodeMessage(message)); err != nil {
		_ = writer.Close()

		return fmt.Errorf("write smtp message: %w", err)
	}

	if err := writer.Close(); err != nil {
		envelopeFrom := message.EnvelopeFrom
		if envelopeFrom == "" {
			envelopeFrom = addressOnly(message.From)
		}

		return fmt.Errorf(
			"close smtp message (envelope from %q, header from %q, authenticated as %q): %w",
			envelopeFrom,
			message.From,
			t.config.Username,
			err,
		)
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("close smtp session: %w", err)
	}

	return nil
}

func (t *SMTPTransport) dial(
	ctx context.Context,
	deadline time.Time,
) (net.Conn, error) {
	if t.config.TLS {
		dialer := &net.Dialer{Deadline: deadline}

		conn, err := tls.DialWithDialer(
			dialer,
			"tcp",
			net.JoinHostPort(t.config.Host, fmt.Sprint(t.config.Port)),
			&tls.Config{
				ServerName: t.config.Host,
				MinVersion: tls.VersionTLS12,
			},
		)
		if err != nil {
			return nil, err
		}

		return conn, nil
	}

	dialer := &net.Dialer{Deadline: deadline}

	return dialer.DialContext(
		ctx,
		"tcp",
		net.JoinHostPort(t.config.Host, fmt.Sprint(t.config.Port)),
	)
}

func encodeMessage(message Message) string {
	return "From: " + message.From + "\r\n" +
		"To: " + strings.Join(message.To, ", ") + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("UTF-8", message.Subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" +
		message.Body + "\r\n"
}

func addressOnly(value string) string {
	parsed, _ := mail.ParseAddress(strings.TrimSpace(value))

	return parsed.Address
}

func addressesOnly(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, addressOnly(value))
	}

	return result
}
