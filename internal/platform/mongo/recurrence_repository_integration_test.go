package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/recurrence"
)

func TestRecurrenceRuleIdempotencyKeyIsUniquePerTarget(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatalf("ensure startup indexes: %v", err)
	}

	now := time.Now().UTC()
	repository := NewRecurrenceRuleRepository(db)

	first := recurrence.Rule{
		ID: "rule-idempotency-1", OwnerID: "idempotency-owner", WorkspaceID: "home",
		Target: recurrence.Task, TargetID: "maintenance-item", ListID: "system:entretien",
		Title: "Review the boiler", Timezone: "UTC", Strategy: recurrence.NewTask,
		Frequency: recurrence.Yearly, Interval: 1, Month: time.April, DayOfMonth: 12,
		StartAt: now, Version: 1, CreatedAt: now, UpdatedAt: now,
		IdempotencyKey: "maintenance-recurrence-v1:item-1",
	}
	if err := repository.Create(ctx, first); err != nil {
		t.Fatalf("create first recurrence rule: %v", err)
	}

	second := first

	second.ID = "rule-idempotency-2"
	if err := repository.Create(ctx, second); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate recurrence idempotency key error = %v, want conflict", err)
	}

	stored, err := repository.GetByIdempotencyKey(
		ctx, first.OwnerID, first.Target, first.TargetID, first.IdempotencyKey,
	)
	if err != nil || stored.ID != first.ID {
		t.Fatalf("idempotent recurrence rule = %+v, err=%v", stored, err)
	}
}
