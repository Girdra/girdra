package household

import (
	"context"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/mailer"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/settings"
)

const invitationSendTimeout = 15 * time.Second

// SMTPInvitationMailer sends invitations with the SMTP server of the runtime
// settings (the one used for operator alerts).
type SMTPInvitationMailer struct {
	settings *settings.Controller
	factory  func(mailer.Config) (mailer.Sender, error)
}

// NewSMTPInvitationMailer reads the SMTP settings at each send.
func NewSMTPInvitationMailer(controller *settings.Controller) *SMTPInvitationMailer {
	return &SMTPInvitationMailer{
		settings: controller,
		factory:  func(config mailer.Config) (mailer.Sender, error) { return mailer.NewService(config, nil) },
	}
}

// AsInvitationMailer exposes the SMTP mailer to the service.
func AsInvitationMailer(value *SMTPInvitationMailer) InvitationMailer { return value }

// SendInvitation sends one invitation synchronously.
func (m *SMTPInvitationMailer) SendInvitation(ctx context.Context, invitation Invitation) error {
	return m.send(ctx, invitation.To, InvitationMessage(invitation))
}

// SendRecoveryLink sends one password recovery link synchronously.
func (m *SMTPInvitationMailer) SendRecoveryLink(
	ctx context.Context,
	email, link string,
	expiresAt time.Time,
) error {
	return m.send(ctx, email, RecoveryMessage(link, expiresAt))
}

func (m *SMTPInvitationMailer) send(ctx context.Context, to string, alert mailer.Alert) error {
	if m == nil || m.settings == nil {
		return ErrMailUnavailable
	}

	snapshot := m.settings.Current()
	if snapshot == nil || !snapshot.State.Settings.MailEnabled() {
		return ErrMailUnavailable
	}

	value := snapshot.State.Settings

	sender, err := m.factory(mailer.Config{
		Host: value.SMTPHost, Port: value.SMTPPort, TLS: value.SMTPUseTLS, StartTLS: value.SMTPUseStartTLS,
		Username: value.SMTPUsername, Password: value.SMTPPassword, From: value.SMTPFrom,
		Recipients: []string{to},
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMailUnavailable, err)
	}

	sendCtx, cancel := context.WithTimeout(ctx, invitationSendTimeout)
	defer cancel()

	return sender.SendAlert(sendCtx, alert)
}

// roleLabel is the name of a role in an e-mail.
func roleLabel(role actor.Role) string {
	switch role {
	case actor.RoleOwner, actor.RoleAdmin, actor.RoleReader:
		return message.Text("role."+string(role), nil)
	default:
		return message.Text("role.member", nil)
	}
}

// InvitationMessage is the text of an invitation e-mail.
func InvitationMessage(invitation Invitation) mailer.Alert {
	values := map[string]string{
		"inviter": invitation.InvitedBy, "role": roleLabel(invitation.Role),
		"link": invitation.Link, "email": invitation.To,
	}

	body := "mail.invitation.body"
	if !invitation.ExpiresAt.IsZero() {
		body, values["expiry"] = "mail.invitation.body_with_password", expiryText(invitation.ExpiresAt)
	}

	return mailer.Alert{Subject: message.Text("mail.invitation.subject", values), Body: message.Text(body, values)}
}

// RecoveryMessage is the text of a password recovery e-mail.
func RecoveryMessage(link string, expiresAt time.Time) mailer.Alert {
	return mailer.Alert{
		Subject: message.Text("mail.recovery.subject", nil),
		Body:    message.Text("mail.recovery.body", map[string]string{"link": link, "expiry": expiryText(expiresAt)}),
	}
}

func expiryText(at time.Time) string { return at.UTC().Format("2006-01-02 15:04 UTC") }
