package household

import (
	"context"
	"fmt"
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

func (m *SMTPInvitationMailer) send(ctx context.Context, to string, message mailer.Alert) error {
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

	return sender.SendAlert(sendCtx, message)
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
	instructions := "Ouvrez " + invitation.Link + " puis connectez-vous avec cette adresse : " +
		invitation.To + ".\n\n"
	if !invitation.ExpiresAt.IsZero() {
		instructions = "Choisissez votre mot de passe avec ce lien personnel, " +
			expiryText(invitation.ExpiresAt) + " :\n" + invitation.Link + "\n\n" +
			"Vous vous connecterez ensuite avec cette adresse : " + invitation.To + ".\n\n"
	}

	return mailer.Alert{
		Subject: invitation.InvitedBy + " vous invite dans son foyer Girdra",
		Body: invitation.InvitedBy + " vous invite à rejoindre son foyer sur Girdra, avec le rôle « " +
			RoleLabel(invitation.Role) + " ».\n\n" + instructions +
			"Vous verrez les espaces, listes et éléments qui vous sont partagés.",
	}
}

// RecoveryMessage is the text of a password recovery e-mail.
func RecoveryMessage(link string, expiresAt time.Time) mailer.Alert {
	return mailer.Alert{
		Subject: "Choisir un nouveau mot de passe Girdra",
		Body: "Choisissez un nouveau mot de passe avec ce lien personnel, " +
			expiryText(expiresAt) + " :\n" + link + "\n\n" +
			"Si vous n’avez rien demandé, ignorez ce message : votre mot de passe ne change pas.",
	}
}

func expiryText(at time.Time) string {
	return "utilisable une seule fois avant le " + at.UTC().Format("02/01/2006 à 15:04") + " (UTC)"
}
