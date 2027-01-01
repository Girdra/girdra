package mailqueue

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

const (
	StatusQueued     = "queued"
	StatusSending    = "sending"
	StatusSent       = "sent"
	StatusFailed     = "failed"
	StatusDeadLetter = "dead_letter"
)

type Mail struct {
	ID               string
	From             string
	Recipients       []string
	Subject          string
	Body             string
	Status           string
	ScheduledAt      time.Time
	StartedAt        *time.Time
	FinishedAt       *time.Time
	LockedUntil      *time.Time
	Attempts         int
	LastError        string
	DeduplicationKey string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (m Mail) Validate() error {
	if strings.TrimSpace(m.ID) == "" || len(m.Recipients) == 0 ||
		strings.TrimSpace(m.Subject) == "" ||
		strings.TrimSpace(m.Body) == "" {
		return fmt.Errorf(
			"%w: mail identity, recipient, subject and body are required",
			domain.ErrInvalid,
		)
	}

	switch m.Status {
	case StatusQueued,
		StatusSending,
		StatusSent,
		StatusFailed,
		StatusDeadLetter:
		return nil
	default:
		return fmt.Errorf("%w: invalid mail status", domain.ErrInvalid)
	}
}

type Repository interface {
	Enqueue(context.Context, Mail) error
	EnqueueUnique(context.Context, Mail) (bool, error)
	ClaimDue(context.Context, time.Time, time.Duration) (Mail, error)
	MarkSent(context.Context, string, time.Time) error
	MarkFailed(context.Context, string, string, time.Time, time.Time, int) error
	MarkDeadLetter(context.Context, string, string, time.Time) error
	Replay(context.Context, string, time.Time) error
}

type Sender interface {
	Send(context.Context, Mail) error
}
