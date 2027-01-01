package app

import (
	"context"
	"errors"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type attachmentItemReader interface {
	GetItem(context.Context, string, string) (productivity.Item, error)
}

type attachmentOwnerReader struct {
	items attachmentItemReader
}

func NewAttachmentOwnerReader(items *productivity.OrganizationService) *attachmentOwnerReader {
	return newAttachmentOwnerReader(items)
}

func newAttachmentOwnerReader(items attachmentItemReader) *attachmentOwnerReader {
	return &attachmentOwnerReader{items: items}
}

func (r *attachmentOwnerReader) ReadOwner(ctx context.Context, owner attachment.Owner) error {
	_, _, err := r.ownerState(ctx, owner)

	return err
}

func (r *attachmentOwnerReader) ValidateOwner(
	ctx context.Context,
	owner attachment.Owner,
	version uint64,
) error {
	currentVersion, archived, err := r.ownerState(ctx, owner)
	if err != nil {
		return err
	}

	if archived {
		return domain.ErrArchived
	}

	if version > 0 && currentVersion != version {
		return domain.ErrConflict
	}

	return nil
}

func (r *attachmentOwnerReader) ownerState(
	ctx context.Context,
	owner attachment.Owner,
) (uint64, bool, error) {
	if err := owner.Validate(); err != nil {
		return 0, false, err
	}

	if owner.Type != attachment.OwnerItem {
		return 0, false, errors.Join(domain.ErrInvalid, errors.New("the owner is out of scope"))
	}

	ownerID, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return 0, false, err
	}

	item, err := r.items.GetItem(ctx, ownerID, owner.ItemID)
	if err != nil {
		return 0, false, err
	}

	return item.Version, item.IsArchived(), nil
}
