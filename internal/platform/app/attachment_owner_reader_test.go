package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type itemAttachmentReaderStub struct {
	owner string
	id    string
	value productivity.Item
	err   error
}

func (r *itemAttachmentReaderStub) GetItem(
	_ context.Context,
	owner string,
	id string,
) (productivity.Item, error) {
	r.owner, r.id = owner, id

	return r.value, r.err
}

func TestAttachmentOwnerReaderValidatesGenericItem(t *testing.T) {
	items := &itemAttachmentReaderStub{
		value: productivity.Item{ID: "item-1", Version: 4},
	}
	reader := newAttachmentOwnerReader(items)
	ctx := domain.WithOwner(context.Background(), "owner-1")

	err := reader.ValidateOwner(
		ctx,
		attachment.Owner{Type: attachment.OwnerItem, ItemID: "item-1"},
		4,
	)
	if err != nil {
		t.Fatalf("ValidateOwner() error = %v", err)
	}

	if items.owner != "owner-1" || items.id != "item-1" {
		t.Fatalf("GetItem scope = %q/%q", items.owner, items.id)
	}
}

func TestAttachmentOwnerReaderRejectsStaleOrArchivedItem(t *testing.T) {
	ctx := domain.WithOwner(context.Background(), "owner-1")
	owner := attachment.Owner{Type: attachment.OwnerItem, ItemID: "item-1"}

	t.Run("stale version", func(t *testing.T) {
		reader := newAttachmentOwnerReader(&itemAttachmentReaderStub{
			value: productivity.Item{Version: 3},
		})
		if err := reader.ValidateOwner(ctx, owner, 4); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("ValidateOwner() error = %v", err)
		}
	})

	t.Run("archived parent", func(t *testing.T) {
		archivedAt := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)

		reader := newAttachmentOwnerReader(&itemAttachmentReaderStub{
			value: productivity.Item{
				Version: 4,
				Archive: domain.Archive{ArchivedAt: &archivedAt},
			},
		})
		if err := reader.ValidateOwner(ctx, owner, 4); !errors.Is(err, domain.ErrArchived) {
			t.Fatalf("ValidateOwner() error = %v", err)
		}
	})
}

func TestAttachmentOwnerReaderReadsArchivedItem(t *testing.T) {
	archivedAt := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	reader := newAttachmentOwnerReader(&itemAttachmentReaderStub{
		value: productivity.Item{
			Version: 4,
			Archive: domain.Archive{ArchivedAt: &archivedAt},
		},
	})
	ctx := domain.WithOwner(context.Background(), "owner-1")

	if err := reader.ReadOwner(
		ctx,
		attachment.Owner{Type: attachment.OwnerItem, ItemID: "item-1"},
	); err != nil {
		t.Fatalf("ReadOwner() error = %v", err)
	}
}

func TestAttachmentOwnerReaderRejectsOutOfScopeOwners(t *testing.T) {
	reader := newAttachmentOwnerReader(&itemAttachmentReaderStub{})

	for _, owner := range []attachment.Owner{
		{Type: "quote"},
		{Type: "purchase"},
	} {
		if err := reader.ReadOwner(context.Background(), owner); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ReadOwner(%s) error = %v, want invalid out-of-scope owner", owner.Type, err)
		}
	}
}
