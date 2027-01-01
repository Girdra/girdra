package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type attachmentCountsRepositoryStub struct {
	counts  map[string]int
	ownerID string
	itemIDs []string
}

func (r *attachmentCountsRepositoryStub) Create(context.Context, attachment.Attachment) error {
	return nil
}

func (*attachmentCountsRepositoryStub) Get(context.Context, string) (attachment.Attachment, error) {
	return attachment.Attachment{}, domain.ErrNotFound
}

func (*attachmentCountsRepositoryStub) List(
	context.Context,
	attachment.Owner,
) ([]attachment.Attachment, error) {
	return nil, nil
}

func (r *attachmentCountsRepositoryStub) CountActiveByItemIDs(
	_ context.Context,
	ownerID string,
	itemIDs []string,
) (map[string]int, error) {
	r.ownerID = ownerID

	r.itemIDs = append([]string(nil), itemIDs...)

	out := make(map[string]int, len(itemIDs))
	for _, id := range itemIDs {
		out[id] = r.counts[id]
	}

	return out, nil
}

func (*attachmentCountsRepositoryStub) Update(context.Context, attachment.Attachment) error {
	return nil
}

type attachmentOwnerReaderTestStub struct{}

func (attachmentOwnerReaderTestStub) ValidateOwner(
	context.Context,
	attachment.Owner,
	uint64,
) error {
	return nil
}

func (attachmentOwnerReaderTestStub) ReadOwner(context.Context, attachment.Owner) error {
	return nil
}

func TestAttachmentPreviewOnlyInlinesRecognizedContent(t *testing.T) {
	tests := []struct {
		name        string
		header      []byte
		contentType string
		disposition string
	}{
		{"PDF", []byte("%PDF-1.7"), "application/pdf", "inline"},
		{"JPEG", []byte{0xff, 0xd8, 0xff, 0xe0}, "image/jpeg", "inline"},
		{"PNG", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, "image/png", "inline"},
		{"WebP", []byte("RIFFxxxxWEBP"), "image/webp", "inline"},
		{"GIF", []byte("GIF89a"), "image/gif", "inline"},
		{"unknown", []byte("<script>alert(1)</script>"), "application/octet-stream", "attachment"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			contentType, disposition := attachmentPreviewType(test.header)
			if contentType != test.contentType || disposition != test.disposition {
				t.Fatalf(
					"preview = (%q, %q), want (%q, %q)",
					contentType,
					disposition,
					test.contentType,
					test.disposition,
				)
			}
		})
	}
}

func TestValidateAttachmentFileSize(t *testing.T) {
	if err := validateAttachmentFileSize(maxAttachmentFileSize); err != nil {
		t.Fatalf("exact limit rejected: %v", err)
	}

	if err := validateAttachmentFileSize(maxAttachmentFileSize + 1); err == nil {
		t.Fatal("size above limit accepted")
	}
}

func TestCountItemAttachmentsScopesItemsToTheRequestedOwnerAndList(t *testing.T) {
	repository := &organizationHTTPRepo{
		lists: map[string]productivity.OrganizationList{
			"list-1": {ID: "list-1", OwnerID: "owner-1"},
		},
		items: map[string]productivity.Item{
			"item-1": {ID: "item-1", ListID: "list-1", OwnerID: "owner-1"},
			"item-2": {ID: "item-2", ListID: "list-1", OwnerID: "owner-1"},
			"other":  {ID: "other", ListID: "list-2", OwnerID: "owner-1"},
		},
	}
	attachments := &attachmentCountsRepositoryStub{
		counts: map[string]int{"item-1": 3},
	}
	handler := &Handler{
		organization: productivity.NewOrganizationService(
			repository,
			fixedClock{},
			organizationHTTPSourceResolver{},
		),
		attachments: attachment.NewService(
			attachments,
			attachmentOwnerReaderTestStub{},
			fixedClock{},
			nil,
		),
	}
	ctx := domain.WithOwner(context.Background(), "owner-1")

	output, err := handler.countItemAttachments(ctx, &attachmentCountsInput{
		ListID:  "list-1",
		ItemIDs: "item-1,item-2,item-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	if output.Body["item-1"] != 3 || output.Body["item-2"] != 0 ||
		attachments.ownerID != "owner-1" || len(attachments.itemIDs) != 2 {
		t.Fatalf(
			"unexpected counts: output=%v owner=%q itemIDs=%v",
			output.Body,
			attachments.ownerID,
			attachments.itemIDs,
		)
	}
}

func TestAttachmentErrorRecordsUnexpectedErrorForAccessLog(t *testing.T) {
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	cause := errors.New("put S3 object in bucket \"documents\": access denied")

	attachmentError(context, cause)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf(
			"status = %d, want %d",
			recorder.Code,
			http.StatusInternalServerError,
		)
	}

	if len(context.Errors) != 1 ||
		!errors.Is(context.Errors.Last().Err, cause) {
		t.Fatalf("Gin error context = %#v, want wrapped cause", context.Errors)
	}
}
