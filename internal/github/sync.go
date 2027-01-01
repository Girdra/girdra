package github

import (
	"context"
	"errors"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/message"
)

type SyncError struct {
	ID          string
	OwnerID     string
	ConnectorID string
	Repository  string
	Detail      message.Detail
	OccurredAt  time.Time
}

type SyncErrorRepository interface {
	Save(context.Context, SyncError) error
	List(context.Context, string, string) ([]SyncError, error)
}

func NewSyncError(owner, connectorID, repository string, detail message.Detail, now time.Time) SyncError {
	return SyncError{
		ID: uuid.NewV7().String(), OwnerID: owner, ConnectorID: connectorID,
		Repository: repository, Detail: detail, OccurredAt: now.UTC(),
	}
}

func (e SyncError) Validate() error {
	if e.ID == "" || e.OwnerID == "" || e.ConnectorID == "" ||
		e.Detail.Message == "" || e.OccurredAt.IsZero() {
		return errors.New("GitHub synchronization error is incomplete")
	}

	return nil
}
