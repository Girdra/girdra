package live

import (
	"errors"
	"time"
	"uuid"
)

var (
	ErrInvalidJournalEvent = errors.New("invalid sync journal event")
	ErrSyncCursorExpired   = errors.New("sync cursor expired")
)

// JournalEvent is the durable, ordered invalidation record used by sync clients.
// It deliberately contains no resource payload or business data.
type JournalEvent struct {
	ID               string    `json:"-"`
	OwnerID          string    `json:"-"`
	WorkspaceID      string    `json:"workspaceId"`
	Seq              uint64    `json:"seq"`
	Entity           string    `json:"entity"`
	EntityID         string    `json:"entityId"`
	Version          uint64    `json:"version"`
	Operation        string    `json:"op"`
	ClientMutationID string    `json:"clientMutationId,omitempty"`
	OccurredAt       time.Time `json:"occurredAt"`
}

// Validate checks the payload invariants shared by journal writers and readers.
func (e JournalEvent) Validate() error {
	if e.ValidateMutation() != nil || e.Seq == 0 || e.OccurredAt.IsZero() {
		return ErrInvalidJournalEvent
	}

	return nil
}

// ValidateMutation checks event fields available before a write commits.
func (e JournalEvent) ValidateMutation() error {
	if e.OwnerID == "" ||
		e.WorkspaceID == "" ||
		e.Entity == "" ||
		e.EntityID == "" ||
		!validJournalOperation(e.Operation) {
		return ErrInvalidJournalEvent
	}

	return nil
}

func validJournalOperation(operation string) bool {
	switch operation {
	case "created", "updated", "status_changed", "archived", "restored", "refetch", "scope_revoked":
		return true
	default:
		return false
	}
}

func NewJournalEvent(
	ownerID, workspaceID, entity, entityID string,
	version uint64,
	operation, clientMutationID string,
) JournalEvent {
	return JournalEvent{
		ID:               uuid.NewV7().String(),
		OwnerID:          ownerID,
		WorkspaceID:      workspaceID,
		Entity:           entity,
		EntityID:         entityID,
		Version:          version,
		Operation:        operation,
		ClientMutationID: clientMutationID,
		OccurredAt:       time.Now().UTC(),
	}
}
