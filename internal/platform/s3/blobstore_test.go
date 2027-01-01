package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
)

type fakeAPI struct {
	objects      map[string][]byte
	contentTypes map[string]string
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		objects:      map[string][]byte{},
		contentTypes: map[string]string{},
	}
}

func (f *fakeAPI) PutObject(
	_ context.Context,
	in *awss3.PutObjectInput,
	_ ...func(*awss3.Options),
) (*awss3.PutObjectOutput, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}

	f.objects[*in.Key] = data
	if in.ContentType != nil {
		f.contentTypes[*in.Key] = *in.ContentType
	}

	return &awss3.PutObjectOutput{}, nil
}

func (f *fakeAPI) GetObject(
	_ context.Context,
	in *awss3.GetObjectInput,
	_ ...func(*awss3.Options),
) (*awss3.GetObjectOutput, error) {
	data, ok := f.objects[*in.Key]
	if !ok {
		return nil, &s3types.NoSuchKey{}
	}

	return &awss3.GetObjectOutput{
		Body: io.NopCloser(bytes.NewReader(data)),
	}, nil
}

func TestNewValidatesConfig(t *testing.T) {
	valid := Config{
		Endpoint:    "https://s3.example.test",
		Region:      "fr-par",
		Bucket:      "documents",
		AccessKeyID: "access-key",
		SecretKey:   "secret-key",
	}

	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{name: "valid", cfg: valid},
		{
			name: "missing endpoint",
			cfg: Config{
				Region:      valid.Region,
				Bucket:      valid.Bucket,
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "relative endpoint",
			cfg: Config{
				Endpoint:    "/s3",
				Region:      valid.Region,
				Bucket:      valid.Bucket,
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "unsupported endpoint scheme",
			cfg: Config{
				Endpoint:    "ftp://s3.example.test",
				Region:      valid.Region,
				Bucket:      valid.Bucket,
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "missing region",
			cfg: Config{
				Endpoint:    valid.Endpoint,
				Bucket:      valid.Bucket,
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "missing bucket",
			cfg: Config{
				Endpoint:    valid.Endpoint,
				Region:      valid.Region,
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "bucket path",
			cfg: Config{
				Endpoint:    valid.Endpoint,
				Region:      valid.Region,
				Bucket:      "/documents",
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "bucket path suffix",
			cfg: Config{
				Endpoint:    valid.Endpoint,
				Region:      valid.Region,
				Bucket:      "documents/",
				AccessKeyID: valid.AccessKeyID,
				SecretKey:   valid.SecretKey,
			},
			want: true,
		},
		{
			name: "missing access key",
			cfg: Config{
				Endpoint:  valid.Endpoint,
				Region:    valid.Region,
				Bucket:    valid.Bucket,
				SecretKey: valid.SecretKey,
			},
			want: true,
		},
		{
			name: "missing secret key",
			cfg: Config{
				Endpoint:    valid.Endpoint,
				Region:      valid.Region,
				Bucket:      valid.Bucket,
				AccessKeyID: valid.AccessKeyID,
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, err := New(tt.cfg)
			if tt.want {
				if err == nil {
					t.Fatal("New() error = nil, want validation error")
				}

				return
			}

			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			if store == nil {
				t.Fatal("New() store = nil")
			}
		})
	}
}

func TestPutComputesSizeAndHashAndOpenRoundTrips(t *testing.T) {
	api := newFakeAPI()
	store := &BlobStore{api: api, bucket: "documents"}
	content := []byte("facture-2026-000123.pdf content")

	stored, err := store.Put(context.Background(), document.Blob{
		Content:     bytes.NewReader(content),
		Filename:    "facture.pdf",
		ContentType: "application/pdf",
	})
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	sum := sha256.Sum256(content)
	if stored.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf(
			"SHA256 = %q, want %q",
			stored.SHA256,
			hex.EncodeToString(sum[:]),
		)
	}

	if stored.Size != int64(len(content)) {
		t.Fatalf("Size = %d, want %d", stored.Size, len(content))
	}

	if stored.Backend != document.BackendS3 {
		t.Fatalf("Backend = %q, want s3", stored.Backend)
	}

	if stored.Key == "" {
		t.Fatal("Key is empty")
	}

	if api.contentTypes[stored.Key] != "application/pdf" {
		t.Fatalf(
			"content type = %q, want application/pdf",
			api.contentTypes[stored.Key],
		)
	}

	reader, err := store.Open(context.Background(), stored.Key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Errorf("close object: %v", err)
		}
	}()

	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}

	if !bytes.Equal(got, content) {
		t.Fatalf("object content = %q, want %q", got, content)
	}
}

func TestPutAppliesConfiguredPrefix(t *testing.T) {
	api := newFakeAPI()
	store := &BlobStore{api: api, bucket: "documents", prefix: "girdra/v1"}

	stored, err := store.Put(
		context.Background(),
		document.Blob{
			Content:     bytes.NewReader([]byte("content")),
			Filename:    "document.txt",
			ContentType: "text/plain",
		},
	)
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	if !strings.HasPrefix(stored.Key, "girdra/v1/") {
		t.Fatalf("key = %q, want configured prefix", stored.Key)
	}
}

func TestPutDefaultsContentType(t *testing.T) {
	api := newFakeAPI()
	store := &BlobStore{api: api, bucket: "documents"}

	stored, err := store.Put(
		context.Background(),
		document.Blob{Content: bytes.NewReader([]byte("content"))},
	)
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	if got := api.contentTypes[stored.Key]; got != "application/octet-stream" {
		t.Fatalf("content type = %q, want application/octet-stream", got)
	}
}

func TestOpenMissingKeyMapsToDomainNotFound(t *testing.T) {
	store := &BlobStore{api: newFakeAPI(), bucket: "documents"}

	_, err := store.Open(context.Background(), "absent")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Open() error = %v, want domain.ErrNotFound", err)
	}
}

func TestTranslateErrorWrapsUnknownError(t *testing.T) {
	source := errors.New("S3 unavailable")

	err := translateError(source)
	if !errors.Is(err, source) {
		t.Fatalf("translateError() error = %v, want wrapping %v", err, source)
	}
}
