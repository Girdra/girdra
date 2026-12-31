package household

import (
	"context"
	"fmt"
	"strings"
	"time"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/mailer"
	"girdra.dev/girdra/internal/settings"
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
	if m == nil || m.settings == nil {
		return ErrMailUnavailable
	}

	snapshot := m.settings.Current()
	if snapshot == nil {
		return ErrMailUnavailable
	}

	value := snapshot.State.Settings
	if strings.TrimSpace(value.SMTPHost) == "" || strings.TrimSpace(value.SMTPFrom) == "" {
		return ErrMailUnavailable
	}

	sender, err := m.factory(mailer.Config{
		Host: value.SMTPHost, Port: value.SMTPPort, TLS: value.SMTPUseTLS, StartTLS: value.SMTPUseStartTLS,
		Username: value.SMTPUsername, Password: value.SMTPPassword, From: value.SMTPFrom,
		Recipients: []string{invitation.To},
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMailUnavailable, err)
	}

	sendCtx, cancel := context.WithTimeout(ctx, invitationSendTimeout)
	defer cancel()

	return sender.SendAlert(sendCtx, InvitationMessage(invitation))
}

// RoleLabel is the French name of a role.
func RoleLabel(role actor.Role) string {
	switch role {
	case actor.RoleOwner:
		return "propriétaire"
	case actor.RoleAdmin:
		return "administrateur"
	case actor.RoleReader:
		return "lecture seule"
	default:
		return "membre"
	}
}

// InvitationMessage is the text of an invitation e-mail.
func InvitationMessage(invitation Invitation) mailer.Alert {
	return mailer.Alert{
		Subject: invitation.InvitedBy + " vous invite dans son foyer Girdra",
		Body: invitation.InvitedBy + " vous invite à rejoindre son foyer sur Girdra, avec le rôle « " +
			RoleLabel(invitation.Role) + " ».\n\n" +
			"Ouvrez " + invitation.Link + " puis choisissez « Se connecter avec Google » avec cette adresse : " +
			invitation.To + ".\n\n" +
			"Vous verrez les espaces, listes et éléments qui vous sont partagés.",
	}
}
