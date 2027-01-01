package attachment

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
)

type repositoryStub struct {
	value       Attachment
	createCalls int
	updateCalls int
	counts      map[string]int
	countOwner  string
	countIDs    []string
}

func (r *repositoryStub) Create(_ context.Context, value Attachment) error {
	r.value = value
	r.createCalls++

	return nil
}

func (r *repositoryStub) Get(context.Context, string) (Attachment, error) {
	if r.value.ID == "" {
		return Attachment{}, domain.ErrNotFound
	}

	return r.value, nil
}

func (r *repositoryStub) List(context.Context, Owner) ([]Attachment, error) {
	return []Attachment{r.value}, nil
}

func (r *repositoryStub) CountActiveByItemIDs(
	_ context.Context,
	owner string,
	ids []string,
) (map[string]int, error) {
	r.countOwner, r.countIDs = owner, append([]string(nil), ids...)

	counts := make(map[string]int, len(ids))
	for _, id := range ids {
		counts[id] = r.counts[id]
	}

	return counts, nil
}

func (r *repositoryStub) Update(_ context.Context, value Attachment) error {
	r.value = value
	r.updateCalls++

	return nil
}

type ownerReaderStub struct {
	err     error
	readErr error
	owner   Owner
	version uint64
	calls   int
}

func (r *ownerReaderStub) ValidateOwner(
	_ context.Context,
	owner Owner,
	version uint64,
) error {
	r.owner, r.version, r.calls = owner, version, r.calls+1

	return r.err
}

func (r *ownerReaderStub) ReadOwner(
	_ context.Context,
	owner Owner,
) error {
	r.owner, r.calls = owner, r.calls+1

	return r.readErr
}

type storeStub struct {
	stored document.StoredBlob
	put    int
}

func (s *storeStub) Put(
	_ context.Context,
	_ document.Blob,
) (document.StoredBlob, error) {
	s.put++

	return s.stored, nil
}

func (s *storeStub) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

type providerStub struct{ store document.BlobStore }

func (p providerStub) Store(
	context.Context,
) (document.BlobStore, error) {
	return p.store, nil
}

func (p providerStub) StoreFor(context.Context, string) (document.BlobStore, error) {
	return p.store, nil
}

type clockStub struct{ now time.Time }

func (c clockStub) Now() time.Time { return c.now }

func TestOwnerValidate(t *testing.T) {
	valid := []Owner{
		{Type: OwnerItem, ItemID: "item"},
	}
	for _, owner := range valid {
		if err := owner.Validate(); err != nil {
			t.Fatalf("valid owner rejected: %+v: %v", owner, err)
		}
	}

	invalid := []Owner{
		{Type: OwnerItem},
		{Type: "purchase", ItemID: "item"},
		{Type: "unknown"},
	}
	for _, owner := range invalid {
		if !errors.Is(owner.Validate(), domain.ErrInvalid) {
			t.Fatalf("invalid owner accepted: %+v", owner)
		}
	}
}

func TestDetectContentTypeAcceptsOnlySupportedSignatures(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "pdf", data: []byte("%PDF-1.7"), want: "application/pdf"},
		{name: "jpeg", data: []byte{0xff, 0xd8, 0xff, 0x00}, want: "image/jpeg"},
		{name: "png", data: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, want: "image/png"},
		{name: "gif", data: []byte("GIF89a"), want: "image/gif"},
		{name: "webp", data: []byte("RIFF\x00\x00\x00\x00WEBP"), want: "image/webp"},
		{name: "html", data: []byte("<html>"), want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := DetectContentType(test.data); got != test.want {
				t.Fatalf("DetectContentType() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPrepareBlobDetectsSupportedTypesFromContent(t *testing.T) {
	tests := []struct {
		name        string
		content     []byte
		contentType string
	}{
		{"PDF", []byte("%PDF-1.7\n"), "application/pdf"},
		{"JPEG", []byte{0xff, 0xd8, 0xff, 0xe0}, "image/jpeg"},
		{"PNG", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, "image/png"},
		{"WebP", []byte("RIFFxxxxWEBP"), "image/webp"},
		{"GIF", []byte("GIF89a"), "image/gif"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			blob, err := prepareBlob(document.Blob{
				Content:     bytes.NewReader(test.content),
				Filename:    "untrusted.bin",
				ContentType: "text/plain",
			})
			if err != nil {
				t.Fatal(err)
			}

			if blob.ContentType != test.contentType {
				t.Fatalf("detected type = %q, want %q", blob.ContentType, test.contentType)
			}

			restored, err := io.ReadAll(blob.Content)
			if err != nil || !bytes.Equal(restored, test.content) {
				t.Fatalf("prepared content = %q, err = %v", restored, err)
			}
		})
	}
}

func TestPrepareBlobRejectsSpoofedClientMIME(t *testing.T) {
	_, err := prepareBlob(document.Blob{
		Content:     strings.NewReader("<script>alert(1)</script>"),
		Filename:    "invoice.pdf",
		ContentType: "application/pdf",
	})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("spoofed PDF content accepted: %v", err)
	}
}

func TestUploadValidatesOwnerBeforeStoring(t *testing.T) {
	repository := &repositoryStub{}
	owners := &ownerReaderStub{err: domain.ErrConflict}
	store := &storeStub{
		stored: document.StoredBlob{Key: "opaque", Size: 4, SHA256: "hash"},
	}
	service := NewService(
		repository,
		owners,
		clockStub{time.Date(2026, 7, 28, 10, 0, 0, 0, time.UTC)},
		providerStub{store},
	)
	owner := Owner{Type: OwnerItem, ItemID: "item"}

	_, err := service.Upload(
		context.Background(),
		owner,
		3,
		document.Blob{
			Content:     strings.NewReader("body"),
			Filename:    "facture.pdf",
			ContentType: "application/pdf",
		},
	)
	if !errors.Is(err, domain.ErrConflict) || owners.calls != 1 ||
		store.put != 0 ||
		repository.createCalls != 0 {
		t.Fatalf(
			"upload did not stop at stale parent: err=%v owner calls=%d puts=%d creates=%d",
			err,
			owners.calls,
			store.put,
			repository.createCalls,
		)
	}
}

func TestUploadCreatesMetadataAfterBlobStorage(t *testing.T) {
	repository := &repositoryStub{}
	owners := &ownerReaderStub{}
	store := &storeStub{
		stored: document.StoredBlob{
			Backend: document.BackendDisk,
			Key:     "not-a-filename",
			Size:    0,
			SHA256:  "abc",
		},
	}
	now := time.Date(2026, 7, 28, 10, 0, 0, 0, time.FixedZone("test", 3600))
	service := NewService(
		repository,
		owners,
		clockStub{now},
		providerStub{store},
	)
	owner := Owner{Type: OwnerItem, ItemID: "item"}

	got, err := service.Upload(
		domain.WithOwner(context.Background(), "owner"),
		owner,
		2,
		document.Blob{
			Content:     strings.NewReader("%PDF-1.7\n"),
			Filename:    "devis.pdf",
			ContentType: "text/html",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID == "" || got.Backend != document.BackendDisk || got.ObjectKey != "not-a-filename" ||
		got.SizeBytes != 0 ||
		got.Version != 1 ||
		got.OwnerID != "owner" ||
		got.ContentType != "application/pdf" ||
		got.CreatedAt.Location() != time.UTC ||
		owners.version != 2 ||
		store.put != 1 ||
		repository.createCalls != 1 {
		t.Fatalf("unexpected attachment: %+v", got)
	}

	if got.ContentType != "application/pdf" {
		t.Fatalf("stored MIME = %q, want application/pdf", got.ContentType)
	}
}

func TestArchiveAndRestoreUseAttachmentVersion(t *testing.T) {
	now := time.Date(2026, 7, 28, 10, 0, 0, 0, time.UTC)

	value, err := New(
		"attachment",
		Owner{Type: OwnerItem, ItemID: "item"},
		document.Blob{Filename: "file.txt", ContentType: "text/plain"},
		document.StoredBlob{Backend: document.BackendS3, Key: "key", SHA256: "hash"},
		now,
	)
	if err != nil {
		t.Fatal(err)
	}

	repository := &repositoryStub{value: value}
	service := NewService(
		repository,
		&ownerReaderStub{},
		clockStub{now.Add(time.Hour)},
		providerStub{},
	)

	if _, err = service.Archive(context.Background(), value.ID, 2); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("got %v", err)
	}

	archived, err := service.Archive(context.Background(), value.ID, 1)
	if err != nil || !archived.IsArchived() || archived.Version != 2 {
		t.Fatalf("archive mismatch: %+v, %v", archived, err)
	}

	restored, err := service.Restore(context.Background(), value.ID, 2)
	if err != nil || restored.IsArchived() || restored.Version != 3 ||
		repository.updateCalls != 2 {
		t.Fatalf("restore mismatch: %+v, %v", restored, err)
	}
}

func TestRenameUsesVersionAndUpdatesOnlyMetadata(t *testing.T) {
	now := time.Date(2026, 7, 28, 10, 0, 0, 0, time.UTC)

	value, err := New(
		"attachment",
		Owner{Type: OwnerItem, ItemID: "item"},
		document.Blob{Filename: "old.txt", ContentType: "text/plain"},
		document.StoredBlob{Backend: document.BackendS3, Key: "key", SHA256: "hash"},
		now,
	)
	if err != nil {
		t.Fatal(err)
	}

	repository := &repositoryStub{value: value}
	owners := &ownerReaderStub{}
	service := NewService(repository, owners, clockStub{now.Add(time.Hour)}, providerStub{})

	if _, err = service.Rename(context.Background(), value.ID, 2, "new.txt"); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("stale rename error = %v", err)
	}

	renamed, err := service.Rename(context.Background(), value.ID, 1, " new.txt ")
	if err != nil {
		t.Fatal(err)
	}

	if renamed.OriginalFilename != "new.txt" || renamed.ObjectKey != "key" ||
		renamed.Version != 2 || repository.updateCalls != 1 || owners.calls != 2 {
		t.Fatalf("unexpected renamed attachment: %+v, calls=%d", renamed, owners.calls)
	}
}

func TestCountActiveByItemsScopesOwnerAndDeduplicatesIDs(t *testing.T) {
	repository := &repositoryStub{counts: map[string]int{"item-1": 2}}
	service := NewService(
		repository,
		&ownerReaderStub{},
		clockStub{},
		providerStub{},
	)

	counts, err := service.CountActiveByItems(
		domain.WithOwner(context.Background(), "owner-1"),
		[]string{"item-1", " item-1 ", "item-2"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if counts["item-1"] != 2 || repository.countOwner != "owner-1" ||
		len(repository.countIDs) != 2 ||
		repository.countIDs[0] != "item-1" || repository.countIDs[1] != "item-2" {
		t.Fatalf("unexpected count request/result: counts=%v owner=%q ids=%v",
			counts, repository.countOwner, repository.countIDs)
	}
}

type backendRecorder struct {
	providerStub
	asked string
}

func (p *backendRecorder) StoreFor(_ context.Context, backend string) (document.BlobStore, error) {
	p.asked = backend

	return nil, domain.ErrInvalid
}

func TestOpenUsesTheBackendOfTheAttachment(t *testing.T) {
	stores := &backendRecorder{}
	service := NewService(
		&repositoryStub{value: Attachment{ID: "attachment", Backend: document.BackendS3}},
		&ownerReaderStub{},
		clockStub{},
		stores,
	)

	if _, _, err := service.Open(context.Background(), "attachment"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("Open() error = %v", err)
	}

	if stores.asked != document.BackendS3 {
		t.Fatalf("opened backend %q, want s3", stores.asked)
	}
}

func TestNewRejectsUnknownBackend(t *testing.T) {
	_, err := New(
		"attachment",
		Owner{Type: OwnerItem, ItemID: "item"},
		document.Blob{Filename: "file.pdf", ContentType: "application/pdf"},
		document.StoredBlob{Key: "key", SHA256: "hash"},
		time.Now(),
	)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("attachment without backend accepted: %v", err)
	}
}
