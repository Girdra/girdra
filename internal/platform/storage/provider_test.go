package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/disk"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

const objectKey = "girdra/2026/01/02/legacy"

type settingsRepository struct{ value settings.RuntimeSettings }

func (r *settingsRepository) Get(context.Context) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r *settingsRepository) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	value.Version++
	r.value = value

	return value, nil
}

type builder struct{}

func (builder) Build(context.Context, settings.State) (any, error) { return struct{}{}, nil }

type sampler string

func (s sampler) LatestKey(_ context.Context, backend string) (string, error) {
	if backend != document.BackendS3 {
		return "", errors.New("unexpected backend")
	}

	return string(s), nil
}

// s3Server holds one object in the bucket "documents" and accepts any write.
func s3Server(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
		case r.URL.Path == "/documents/"+objectKey:
			_, _ = io.WriteString(w, "legacy content")
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
		}
	}))
	t.Cleanup(server.Close)

	return server.URL
}

func s3Settings(endpoint string) settings.RuntimeSettings {
	return settings.RuntimeSettings{
		AuthDisabled: true, SessionSecret: strings.Repeat("s", 32), Version: 1,
		ObjectStorageEnabled: true, ObjectStorageEndpoint: endpoint, ObjectStorageRegion: "region",
		ObjectStorageBucket: "documents", ObjectStoragePrefix: "girdra", ObjectStorageAccessKeyID: "access",
		ObjectStorageSecretKey: "secret", ObjectStorageUsePathStyle: true,
	}
}

func setup(
	t *testing.T, value settings.RuntimeSettings, directory string, keys sampler,
) (*Provider, *settings.Controller) {
	t.Helper()

	controller := settings.NewController(
		settings.NewService(&settingsRepository{value: value}, domain.UTCClock{}),
		builder{}, zap.NewNop(), settings.EnvironmentTest,
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	provider := NewProvider(controller, disk.New(directory), keys)
	controller.WithChangeCheck(provider.CheckChange)

	return provider, controller
}

func put(t *testing.T, provider *Provider) document.StoredBlob {
	t.Helper()

	store, err := provider.Store(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	stored, err := store.Put(context.Background(), document.Blob{Content: strings.NewReader("new content")})
	if err != nil {
		t.Fatal(err)
	}

	return stored
}

func read(t *testing.T, provider *Provider, backend, key string) string {
	t.Helper()

	store, err := provider.StoreFor(context.Background(), backend)
	if err != nil {
		t.Fatal(err)
	}

	content, err := store.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = content.Close() }()

	data, err := io.ReadAll(content)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func unusableDirectory(t *testing.T) string {
	t.Helper()

	name := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(name, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return name
}

func TestFilesStayReadableWhenTheStorageChangesBothWays(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	value := s3Settings("")
	value.ObjectStorageEnabled = false
	provider, controller := setup(t, value, t.TempDir(), "")

	onDisk := put(t, provider)
	if onDisk.Backend != document.BackendDisk {
		t.Fatalf("default backend = %q, want disk", onDisk.Backend)
	}

	if _, err := provider.StoreFor(ctx, document.BackendS3); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("S3 without settings = %v, want invalid", err)
	}

	stored, err := controller.Update(ctx, s3Settings(s3Server(t)))
	if err != nil {
		t.Fatal(err)
	}

	if onS3 := put(t, provider); onS3.Backend != document.BackendS3 || !strings.HasPrefix(onS3.Key, "girdra/") {
		t.Fatalf("blob with S3 enabled = %+v", onS3)
	}

	if got := read(t, provider, onDisk.Backend, onDisk.Key); got != "new content" {
		t.Fatalf("disk file after enabling S3 = %q", got)
	}

	stored.ObjectStorageEnabled = false
	if _, err = controller.Update(ctx, stored); err != nil {
		t.Fatal(err)
	}

	if got := read(t, provider, document.BackendS3, objectKey); got != "legacy content" {
		t.Fatalf("S3 file after disabling S3 = %q", got)
	}
}

func TestStoreForRejectsUnknownBackend(t *testing.T) {
	provider, _ := setup(t, s3Settings("http://127.0.0.1:1"), t.TempDir(), "")
	if _, err := provider.StoreFor(context.Background(), "tape"); err == nil {
		t.Fatal("unknown backend accepted")
	}
}

func TestChangeThatLosesS3FilesIsRefused(t *testing.T) {
	endpoint := s3Server(t)
	otherBucket := func(value *settings.RuntimeSettings) { value.ObjectStorageBucket = "empty" }

	tests := []struct {
		name    string
		current string
		sample  sampler
		change  func(*settings.RuntimeSettings)
		refused bool
	}{
		{"other bucket", "documents", objectKey, otherBucket, true},
		{"cleared settings", "documents", objectKey, func(value *settings.RuntimeSettings) {
			value.ObjectStorageEnabled = false
			value.ObjectStorageEndpoint = ""
		}, true},
		{"new prefix", "documents", objectKey, func(value *settings.RuntimeSettings) {
			value.ObjectStoragePrefix = "other"
		}, false},
		{"new credentials", "documents", objectKey, func(value *settings.RuntimeSettings) {
			value.ObjectStorageSecretKey = "rotated"
		}, false},
		{"no S3 file", "documents", "", otherBucket, false},
		{"already unreadable", "lost", objectKey, otherBucket, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			current := s3Settings(endpoint)
			current.ObjectStorageBucket = test.current
			_, controller := setup(t, current, t.TempDir(), test.sample)

			next := current
			test.change(&next)

			_, err := controller.Update(context.Background(), next)
			if !test.refused {
				if err != nil {
					t.Fatal(err)
				}

				return
			}

			// A missing object must not be reported as a missing page.
			if !errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrNotFound) {
				t.Fatalf("Update() error = %v, want invalid", err)
			}

			if got := controller.Current().State.Settings; got.ObjectStorageBucket != test.current ||
				!got.ObjectStorageEnabled {
				t.Fatalf("refused settings were applied: %+v", got)
			}
		})
	}
}

func TestUnwritableDirectoryStopsTheStartUnlessS3IsEnabled(t *testing.T) {
	value := s3Settings("http://127.0.0.1:1")
	provider, controller := setup(t, value, unusableDirectory(t), "")

	if err := provider.CheckStart(zap.NewNop()); err != nil {
		t.Fatalf("start with S3 enabled = %v", err)
	}

	next := value
	next.ObjectStorageEnabled = false

	if _, err := controller.Update(context.Background(), next); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("switch to an unwritable directory = %v, want invalid", err)
	}

	provider, _ = setup(t, next, unusableDirectory(t), "")
	if err := provider.CheckStart(zap.NewNop()); err == nil || !strings.Contains(err.Error(), "GIRDRA_FILES_DIR") {
		t.Fatalf("start on disk = %v, want a clear failure", err)
	}
}
