package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/disk"
)

type diskAttachmentRepository struct {
	attachmentCountsRepositoryStub
	value attachment.Attachment
}

func (r *diskAttachmentRepository) Create(_ context.Context, value attachment.Attachment) error {
	r.value = value

	return nil
}

func (r *diskAttachmentRepository) Get(_ context.Context, id string) (attachment.Attachment, error) {
	if id != r.value.ID {
		return attachment.Attachment{}, domain.ErrNotFound
	}

	return r.value, nil
}

type switchableOwnerReader struct{ err error }

func (r *switchableOwnerReader) ValidateOwner(context.Context, attachment.Owner, uint64) error {
	return r.err
}

func (r *switchableOwnerReader) ReadOwner(context.Context, attachment.Owner) error { return r.err }

type diskProvider struct{ store *disk.BlobStore }

func (p diskProvider) Store(context.Context) (document.BlobStore, error) { return p.store, nil }

func (p diskProvider) StoreFor(_ context.Context, backend string) (document.BlobStore, error) {
	if backend != document.BackendDisk {
		return nil, errors.New("unexpected backend")
	}

	return p.store, nil
}

func uploadFile(t *testing.T, url, filename string, content []byte) *http.Response {
	t.Helper()

	var body bytes.Buffer

	form := multipart.NewWriter(&body)
	for name, value := range map[string]string{"ownerType": "item", "itemId": "item-1", "parentVersion": "1"} {
		if err := form.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}

	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = part.Write(content); err != nil {
		t.Fatal(err)
	}

	if err = form.Close(); err != nil {
		t.Fatal(err)
	}

	response, err := http.Post(url+"/api/v1/attachments", form.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	return response
}

func TestDiskAttachmentsKeepTheChecksOfTheAPI(t *testing.T) {
	directory := t.TempDir()
	repository := &diskAttachmentRepository{}
	owners := &switchableOwnerReader{}
	server := testRouterWithPurchases(t, nil, func(h *Handler) {
		h.attachments = attachment.NewService(
			repository, owners, fixedClock{}, diskProvider{disk.New(directory)},
		)
	})
	t.Cleanup(server.Close)

	content := []byte("%PDF-1.7\ncontent")

	response := uploadFile(t, server.URL, "../../study \"1\".pdf", content)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("upload status = %d", response.StatusCode)
	}

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(raw), repository.value.ObjectKey) || strings.Contains(string(raw), directory) {
		t.Fatalf("response exposes the storage: %s", raw)
	}

	var created attachmentBody
	if err = json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}

	preview := func(id string) *http.Response {
		t.Helper()

		response, err := http.Get(server.URL + "/api/v1/attachments/" + id + "/preview")
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = response.Body.Close() })

		return response
	}

	response = preview(created.ID)

	got, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || !bytes.Equal(got, content) {
		t.Fatalf("preview = %d %q, %v", response.StatusCode, got, err)
	}

	if response.Header.Get("Content-Type") != "application/pdf" ||
		response.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(response.Header.Get("Content-Disposition"), "inline; filename") {
		t.Fatalf("preview headers = %v", response.Header)
	}

	// Content replaced on disk by something else is downloaded, never displayed.
	name := filepath.Join(directory, filepath.FromSlash(repository.value.ObjectKey))
	if err = os.WriteFile(name, []byte("<script>1</script>")[:len(content)], 0o600); err != nil {
		t.Fatal(err)
	}

	response = preview(created.ID)
	if response.Header.Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(response.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("unknown content headers = %v", response.Header)
	}

	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	}

	if response = preview(created.ID); response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing file status = %d", response.StatusCode)
	}

	owners.err = domain.ErrNotFound

	if response = preview(created.ID); response.StatusCode != http.StatusNotFound {
		t.Fatalf("preview without access = %d", response.StatusCode)
	}

	if response = uploadFile(t, server.URL, "a.pdf", content); response.StatusCode != http.StatusNotFound {
		t.Fatalf("upload without access = %d", response.StatusCode)
	}

	owners.err = nil

	for name, refused := range map[string][]byte{
		"page.pdf": []byte("<html>"),
		"big.pdf":  append([]byte("%PDF-"), make([]byte, maxAttachmentFileSize)...),
	} {
		if response = uploadFile(t, server.URL, name, refused); response.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s status = %d", name, response.StatusCode)
		}
	}
}

type localStorageStub struct{ err error }

func (s localStorageStub) Check() error { return s.err }

func TestRuntimeSettingsReportUnwritableDirectory(t *testing.T) {
	for _, want := range []bool{true, false} {
		var err error
		if !want {
			err = errors.New("read-only file system")
		}

		server := testRouterWithPurchases(t, nil, func(h *Handler) {
			ConfigureLocalStorage(h, localStorageStub{err})
		})
		t.Cleanup(server.Close)

		response, getErr := http.Get(server.URL + "/api/v1/settings/runtime")
		if getErr != nil {
			t.Fatal(getErr)
		}

		defer func() { _ = response.Body.Close() }()

		var body struct {
			LocalStorageWritable *bool `json:"localStorageWritable"`
		}
		if decodeErr := json.NewDecoder(response.Body).Decode(&body); decodeErr != nil {
			t.Fatal(decodeErr)
		}

		if body.LocalStorageWritable == nil || *body.LocalStorageWritable != want {
			t.Fatalf("localStorageWritable = %v, want %v", body.LocalStorageWritable, want)
		}
	}
}
