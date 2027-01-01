package option

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type repoStub struct{ values []Option }

func (r *repoStub) Create(_ context.Context, o Option) error {
	r.values = append(r.values, o)

	return nil
}

func (r *repoStub) Update(_ context.Context, o Option) error {
	for i := range r.values {
		if r.values[i].ID == o.ID {
			r.values[i] = o

			return nil
		}
	}

	return domain.ErrNotFound
}

func (r *repoStub) Get(_ context.Context, id string) (Option, error) {
	for _, o := range r.values {
		if o.ID == id {
			return o, nil
		}
	}

	return Option{}, domain.ErrNotFound
}

func (r *repoStub) List(_ context.Context, f Filter) ([]Option, error) {
	var out []Option

	for _, o := range r.values {
		if f.Type != "" && o.Type != f.Type {
			continue
		}

		if f.Active != nil && o.Active != *f.Active {
			continue
		}

		out = append(out, o)
	}

	return out, nil
}

func options() *repoStub {
	now := time.Now().UTC()
	a, _ := New("a", "purchase_status", "A", 0, now)
	b, _ := New("b", "purchase_status", "B", 1, now)
	c, _ := New("c", "purchase_status", "C", 2, now)

	return &repoStub{values: []Option{c, a, b}}
}

func TestValidateBudgetCategoryReference(t *testing.T) {
	now := time.Now().UTC()
	active, _ := New("category", "budget_category", "Equipment", 0, now)
	inactive, _ := New("inactive", "budget_category", "Ancienne", 1, now)
	_ = inactive.ArchiveAt(now)
	repo := &repoStub{values: []Option{active, inactive}}

	if err := ValidateReference(context.Background(), repo, "category", "budget_category"); err != nil {
		t.Fatalf("active budget category rejected: %v", err)
	}

	if err := ValidateReference(context.Background(), repo, "inactive", "budget_category"); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("inactive budget category accepted: %v", err)
	}

	if err := ValidateReference(context.Background(), repo, "category", "room"); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("category with wrong option type accepted: %v", err)
	}
}

func TestArchiveRestore(t *testing.T) {
	r := options()

	o := &r.values[0]
	if err := o.ArchiveAt(time.Now()); err != nil {
		t.Fatal(err)
	}

	if o.Active || !o.IsArchived() {
		t.Fatal("not archived")
	}

	if err := o.RestoreAt(time.Now()); err != nil {
		t.Fatal(err)
	}

	if !o.Active || o.IsArchived() {
		t.Fatal("not restored")
	}
}

type usageStub struct{ used bool }

func (u usageStub) IsUsed(
	context.Context,
	string,
) (bool, error) {
	return u.used, nil
}

type clockStub struct{ now time.Time }

func (c clockStub) Now() time.Time { return c.now }

func TestServiceRejectsStaleVersionAndUsedArchive(t *testing.T) {
	r := options()
	now := time.Now().UTC()
	svc := NewServiceWithUsage(
		r,
		clockStub{now},
		usageStub{used: true},
	)
	current, _ := r.Get(context.Background(), "a")
	stale := current

	stale.Version--
	if _, err := svc.Update(context.Background(), stale); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("stale update: %v", err)
	}

	if _, err := svc.Archive(context.Background(), current.ID, current.Version); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("used archive: %v", err)
	}
}

func TestServiceRejectsOptionTypeChange(t *testing.T) {
	r := options()
	current, _ := r.Get(context.Background(), "a")
	current.Type = "room"

	svc := NewService(r, clockStub{time.Now()})
	if _, err := svc.Update(context.Background(), current); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("type change: %v", err)
	}
}
