package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// DeadlineOccurrence is a normalized, UTC deadline emitted by an item
// repository adapter. The workflow package deliberately does not interpret
// item schemas or decide which configured field represents a deadline.
type DeadlineOccurrence struct {
	OwnerID, WorkspaceID string
	Source, Event        string
	ItemID               string
	LocationID           string
	Status               string
	AgeDays              int
	Attributes           map[string]string
	// Identity is stable for one configured deadline occurrence.
	Identity string
	DueAt    time.Time
	Inputs   map[string]Value
}

// DeadlineSource returns a bounded, ordered page of normalized, already-due
// deadlines after an opaque cursor. Implementations own configuration
// interpretation and must apply the supplied UTC instant when filtering.
type DeadlineSource interface {
	ListDeadlines(
		context.Context,
		string,
		int,
		time.Time,
	) (occurrences []DeadlineOccurrence, nextCursor string, hasMore bool, err error)
}

// DeadlineAdapter dispatches a due item to matching active workflow
// definitions. A caller owns discovery and cursoring; workflow execution
// persistence provides deduplication for each workflow/occurrence key.
type DeadlineAdapter struct{ service *Service }

func NewDeadlineAdapter(service *Service) *DeadlineAdapter {
	return &DeadlineAdapter{service: service}
}

func (a *DeadlineAdapter) Dispatch(ctx context.Context, occurrence DeadlineOccurrence, now time.Time) error {
	if a == nil || a.service == nil || !validKey(occurrence.OwnerID) ||
		!validKey(occurrence.WorkspaceID) || !validKey(occurrence.Source) ||
		!validKey(occurrence.Event) || !validKey(occurrence.ItemID) ||
		!validKey(occurrence.Identity) ||
		occurrence.DueAt.IsZero() {
		return fmt.Errorf("%w: invalid deadline occurrence", ErrInvalid)
	}

	dueAt := occurrence.DueAt.UTC()
	if dueAt.After(now.UTC()) {
		return nil
	}

	workflows, err := a.service.List(ctx, occurrence.OwnerID, occurrence.WorkspaceID, false)
	if err != nil {
		return err
	}

	digest := sha256.Sum256([]byte(occurrence.Identity))
	key := "deadline/" + hex.EncodeToString(digest[:])

	for _, candidate := range workflows {
		if !candidate.Active || candidate.ArchivedAt != nil ||
			(!matchesDeadline(candidate, occurrence) && !matchesStatusAge(candidate, occurrence)) {
			continue
		}

		if _, err := a.service.Run(ctx, occurrence.OwnerID, occurrence.WorkspaceID,
			candidate.ID, key, occurrence.Inputs); err != nil {
			return err
		}
	}

	return nil
}

// PollDeadlines processes no more than limit source records. Retrying a page is
// safe because Dispatch keys each workflow execution by the stable identity.
func (a *DeadlineAdapter) PollDeadlines(
	ctx context.Context,
	source DeadlineSource,
	cursor string,
	limit int,
	now time.Time,
) (string, bool, error) {
	if a == nil || source == nil || limit < 1 {
		return cursor, false, fmt.Errorf("%w: deadline source and positive limit are required", ErrInvalid)
	}

	if now.IsZero() {
		return cursor, false, fmt.Errorf("%w: polling instant is required", ErrInvalid)
	}

	pollNow := now.UTC()

	occurrences, next, more, err := source.ListDeadlines(ctx, cursor, limit, pollNow)
	if err != nil {
		return cursor, false, err
	}

	for _, occurrence := range occurrences {
		if occurrence.DueAt.IsZero() || occurrence.DueAt.UTC().After(pollNow) {
			return cursor, false, fmt.Errorf("%w: deadline source returned a future occurrence", ErrInvalid)
		}
	}

	if len(occurrences) > limit ||
		len(occurrences) > 0 && next == "" ||
		next == cursor && (len(occurrences) > 0 || more) ||
		more && next == "" {
		return cursor, false, fmt.Errorf("%w: deadline source returned an invalid page", ErrInvalid)
	}

	for _, occurrence := range occurrences {
		if err := a.Dispatch(ctx, occurrence, pollNow); err != nil {
			return cursor, false, err
		}
	}

	return next, more, nil
}

func matchesStatusAge(candidate Workflow, occurrence DeadlineOccurrence) bool {
	for _, trigger := range candidate.Triggers {
		if trigger.Kind != StatusAge || trigger.Source != occurrence.Source ||
			trigger.Event != occurrence.Event || trigger.Status != occurrence.Status || trigger.Days != occurrence.AgeDays ||
			trigger.LocationID != occurrence.LocationID {
			continue
		}

		matches := true

		for _, condition := range trigger.Conditions {
			if occurrence.Attributes[condition.Field] != condition.Equals {
				matches = false

				break
			}
		}

		if matches {
			return true
		}
	}

	return false
}

func matchesDeadline(candidate Workflow, occurrence DeadlineOccurrence) bool {
	for _, trigger := range candidate.Triggers {
		if trigger.Kind == Deadline && trigger.Source == occurrence.Source && trigger.Event == occurrence.Event {
			return true
		}
	}

	return false
}
