// Package attachment manages metadata for documents stored outside MongoDB.
package attachment

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/document"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/technical"
)

const (
	OwnerItem = string(technical.AttachmentOwnerItem)
)

// Owner identifies the business resource to which an attachment belongs.
type Owner struct {
	Type   string
	ItemID string
}

func (o Owner) normalized() Owner {
	o.Type = strings.TrimSpace(o.Type)
	o.ItemID = strings.TrimSpace(o.ItemID)

	return o
}

// Validate rejects incomplete and ambiguous owners.
func (o Owner) Validate() error {
	o = o.normalized()
	switch o.Type {
	case OwnerItem:
		if err := domain.RequireText("item id", o.ItemID); err != nil {
			return err
		}
	default:
		return fmt.Errorf(
			"%w: unsupported attachment owner type",
			domain.ErrInvalid,
		)
	}

	return nil
}

// Attachment is durable metadata. Its content is held by a document.BlobStore.
type Attachment struct {
	ID      string
	OwnerID string
	Owner   Owner
	// Backend names the store that holds the content under ObjectKey.
	Backend          string
	ObjectKey        string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	SHA256           string
	Version          uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

func New(
	id string,
	owner Owner,
	blob document.Blob,
	stored document.StoredBlob,
	now time.Time,
) (Attachment, error) {
	attachment := Attachment{
		ID:               strings.TrimSpace(id),
		Owner:            owner.normalized(),
		Backend:          stored.Backend,
		ObjectKey:        strings.TrimSpace(stored.Key),
		OriginalFilename: strings.TrimSpace(blob.Filename),
		ContentType:      strings.TrimSpace(blob.ContentType),
		SizeBytes:        stored.Size,
		SHA256:           strings.TrimSpace(stored.SHA256),
		Version:          1,
		CreatedAt:        now.UTC(),
		UpdatedAt:        now.UTC(),
	}
	if err := attachment.Validate(); err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

func (a Attachment) Validate() error {
	for field, value := range map[string]string{
		"id":                a.ID,
		"object key":        a.ObjectKey,
		"original filename": a.OriginalFilename,
		"content type":      a.ContentType,
		"sha256":            a.SHA256,
	} {
		if err := domain.RequireText(field, value); err != nil {
			return err
		}
	}

	if a.Backend != document.BackendDisk && a.Backend != document.BackendS3 {
		return fmt.Errorf("%w: unknown storage backend %q", domain.ErrInvalid, a.Backend)
	}

	if err := a.Owner.Validate(); err != nil {
		return err
	}

	if err := domain.RequireNonNegative("size bytes", a.SizeBytes); err != nil {
		return err
	}

	if a.Version == 0 {
		return fmt.Errorf("%w: version must be positive", domain.ErrInvalid)
	}

	return nil
}

func (a *Attachment) ArchiveAt(now time.Time) error {
	if err := a.Archive.ArchiveAt(now); err != nil {
		return err
	}

	a.UpdatedAt = now.UTC()

	return nil
}

func (a *Attachment) RestoreAt(now time.Time) error {
	if err := a.Restore(); err != nil {
		return err
	}

	a.UpdatedAt = now.UTC()

	return nil
}

func (a *Attachment) RenameAt(filename string, now time.Time) error {
	filename = strings.TrimSpace(filename)
	if err := domain.RequireText("original filename", filename); err != nil {
		return err
	}

	a.OriginalFilename = filename
	a.UpdatedAt = now.UTC()

	return nil
}

// Repository persists attachment metadata only.
type Repository interface {
	Create(context.Context, Attachment) error
	Get(context.Context, string) (Attachment, error)
	List(context.Context, Owner) ([]Attachment, error)
	CountActiveByItemIDs(context.Context, string, []string) (map[string]int, error)
	Update(context.Context, Attachment) error
}

// KeySampler finds one stored file of a backend, to test that it stays readable.
type KeySampler interface {
	// LatestKey returns an empty string when the backend holds no attachment.
	LatestKey(ctx context.Context, backend string) (string, error)
}

// OwnerReader validates an owner against its parent aggregate.
// It must return domain.ErrNotFound for an absent parent, price item, or product;
// domain.ErrArchived for archived parents or nested resources; and domain.ErrConflict
// when parentVersion is stale.
type OwnerReader interface {
	ValidateOwner(context.Context, Owner, uint64) error
	ReadOwner(context.Context, Owner) error
}

type Service struct {
	repository Repository
	owners     OwnerReader
	clock      domain.Clock
	stores     document.StoreProvider
}

func NewService(
	repository Repository,
	owners OwnerReader,
	clock domain.Clock,
	stores document.StoreProvider,
) *Service {
	return &Service{
		repository: repository,
		owners:     owners,
		clock:      clock,
		stores:     stores,
	}
}

// Upload validates the current parent aggregate before storing content and metadata.
func (s *Service) Upload(
	ctx context.Context,
	owner Owner,
	parentVersion uint64,
	blob document.Blob,
) (Attachment, error) {
	owner = owner.normalized()
	if err := owner.Validate(); err != nil {
		return Attachment{}, err
	}

	if parentVersion == 0 {
		return Attachment{}, fmt.Errorf(
			"%w: parent version must be positive",
			domain.ErrInvalid,
		)
	}

	if err := s.owners.ValidateOwner(ctx, owner, parentVersion); err != nil {
		return Attachment{}, err
	}

	ownerID, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return Attachment{}, err
	}

	blob, err = prepareBlob(blob)
	if err != nil {
		return Attachment{}, err
	}

	store, err := s.stores.Store(ctx)
	if err != nil {
		return Attachment{}, err
	}

	stored, err := store.Put(ctx, blob)
	if err != nil {
		return Attachment{}, err
	}

	id := uuid.NewV7().String()

	attachment, err := New(id, owner, blob, stored, s.clock.Now())
	if err != nil {
		return Attachment{}, err
	}

	attachment.OwnerID = ownerID

	if err := s.repository.Create(ctx, attachment); err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

func validateBlob(blob document.Blob) error {
	if err := domain.RequireText("original filename", strings.TrimSpace(blob.Filename)); err != nil {
		return err
	}

	if blob.Content == nil {
		return fmt.Errorf("%w: file content is required", domain.ErrInvalid)
	}

	return nil
}

func prepareBlob(blob document.Blob) (document.Blob, error) {
	if err := validateBlob(blob); err != nil {
		return document.Blob{}, err
	}

	header := make([]byte, 512)

	size, err := io.ReadFull(blob.Content, header)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return document.Blob{}, err
	}

	contentType := DetectContentType(header[:size])
	if contentType == "" {
		return document.Blob{}, fmt.Errorf(
			"%w: formats autorisés : PDF, JPEG, PNG, WebP et GIF",
			domain.ErrInvalid,
		)
	}

	blob.ContentType = contentType
	blob.Content = io.MultiReader(bytes.NewReader(header[:size]), blob.Content)

	return blob, nil
}

// DetectContentType accepts only supported file signatures, not the MIME type
// or extension supplied by the client.
func DetectContentType(header []byte) string {
	switch {
	case bytes.HasPrefix(header, []byte("%PDF-")):
		return "application/pdf"
	case bytes.HasPrefix(header, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case bytes.HasPrefix(header, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "image/png"
	case bytes.HasPrefix(header, []byte("GIF87a")), bytes.HasPrefix(header, []byte("GIF89a")):
		return "image/gif"
	case len(header) >= 12 &&
		bytes.Equal(header[:4], []byte("RIFF")) &&
		bytes.Equal(header[8:12], []byte("WEBP")):
		return "image/webp"
	default:
		return ""
	}
}

func (s *Service) Archive(
	ctx context.Context,
	id string,
	version uint64,
) (Attachment, error) {
	return s.archive(ctx, id, version, true)
}

func (s *Service) Restore(
	ctx context.Context,
	id string,
	version uint64,
) (Attachment, error) {
	return s.archive(ctx, id, version, false)
}

func (s *Service) Rename(
	ctx context.Context,
	id string,
	version uint64,
	filename string,
) (Attachment, error) {
	filename = strings.TrimSpace(filename)
	if err := domain.RequireText("original filename", filename); err != nil {
		return Attachment{}, err
	}

	if strings.ContainsAny(filename, `/\`) || len(filename) > 255 {
		return Attachment{}, fmt.Errorf("%w: invalid filename", domain.ErrInvalid)
	}

	attachment, err := s.repository.Get(ctx, id)
	if err != nil {
		return Attachment{}, err
	}

	if err := s.owners.ReadOwner(ctx, attachment.Owner); err != nil {
		return Attachment{}, err
	}

	if attachment.Version != version {
		return Attachment{}, domain.ErrConflict
	}

	if attachment.IsArchived() {
		return Attachment{}, domain.ErrArchived
	}

	if attachment.OriginalFilename == filename {
		return attachment, nil
	}

	if err := attachment.RenameAt(filename, s.clock.Now()); err != nil {
		return Attachment{}, err
	}

	attachment.Version++
	if err := s.repository.Update(ctx, attachment); err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

func (s *Service) archive(
	ctx context.Context,
	id string,
	version uint64,
	archive bool,
) (Attachment, error) {
	attachment, err := s.repository.Get(ctx, id)
	if err != nil {
		return Attachment{}, err
	}

	if err := s.owners.ReadOwner(ctx, attachment.Owner); err != nil {
		return Attachment{}, err
	}

	if attachment.Version != version {
		return Attachment{}, domain.ErrConflict
	}

	if archive {
		err = attachment.ArchiveAt(s.clock.Now())
	} else {
		err = attachment.RestoreAt(s.clock.Now())
	}

	if err != nil {
		return Attachment{}, err
	}

	attachment.Version++
	if err = s.repository.Update(ctx, attachment); err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

func (s *Service) Get(ctx context.Context, id string) (Attachment, error) {
	attachment, err := s.repository.Get(ctx, id)
	if err != nil {
		return Attachment{}, err
	}

	if err := s.owners.ReadOwner(ctx, attachment.Owner); err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

// Open opens an active attachment from the store that holds it, whatever the store of new files is.
func (s *Service) Open(
	ctx context.Context,
	id string,
) (Attachment, io.ReadCloser, error) {
	attachment, err := s.Get(ctx, id)
	if err != nil {
		return Attachment{}, nil, err
	}

	if attachment.IsArchived() {
		return Attachment{}, nil, domain.ErrArchived
	}

	store, err := s.stores.StoreFor(ctx, attachment.Backend)
	if err != nil {
		return Attachment{}, nil, err
	}

	content, err := store.Open(ctx, attachment.ObjectKey)
	if err != nil {
		return Attachment{}, nil, err
	}

	return attachment, content, nil
}

func (s *Service) List(ctx context.Context, owner Owner) ([]Attachment, error) {
	owner = owner.normalized()
	if err := owner.Validate(); err != nil {
		return nil, err
	}

	if err := s.owners.ReadOwner(ctx, owner); err != nil {
		return nil, err
	}

	return s.repository.List(ctx, owner)
}

// CountActiveByItems returns active attachment counts scoped to the authenticated owner.
func (s *Service) CountActiveByItems(
	ctx context.Context,
	itemIDs []string,
) (map[string]int, error) {
	ownerID, err := domain.OwnerFromContext(ctx)
	if err != nil {
		return nil, err
	}

	if len(itemIDs) > 200 {
		return nil, fmt.Errorf("%w: at most 200 item ids may be counted", domain.ErrInvalid)
	}

	unique := make([]string, 0, len(itemIDs))

	seen := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		id = strings.TrimSpace(id)
		if err := domain.RequireText("item id", id); err != nil {
			return nil, err
		}

		if _, exists := seen[id]; exists {
			continue
		}

		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	if len(unique) == 0 {
		return map[string]int{}, nil
	}

	return s.repository.CountActiveByItemIDs(ctx, ownerID, unique)
}
