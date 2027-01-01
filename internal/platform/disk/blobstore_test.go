package disk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
)

func files(t *testing.T, directory string) []string {
	t.Helper()

	var found []string

	err := filepath.WalkDir(directory, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found = append(found, name)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestPutThenOpenReturnsTheContent(t *testing.T) {
	directory := t.TempDir()
	store := New(directory)
	content := bytes.Repeat([]byte("girdra"), 100_000)

	stored, err := store.Put(context.Background(), document.Blob{Content: bytes.NewReader(content)})
	if err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(content)
	if stored.Backend != document.BackendDisk || stored.Size != int64(len(content)) ||
		stored.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("unexpected blob: %+v", stored)
	}

	reader, err := store.Open(context.Background(), stored.Key)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = reader.Close() }()

	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("read %d bytes, err = %v", len(got), err)
	}

	if found := files(t, directory); len(found) != 1 {
		t.Fatalf("files = %v, want the attachment only", found)
	}

	info, err := os.Stat(filepath.Join(directory, stored.Key))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, err = %v", info.Mode(), err)
	}

	info, err = os.Stat(filepath.Dir(filepath.Join(directory, stored.Key)))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode = %v, err = %v", info.Mode(), err)
	}
}

func TestPutLeavesNothingBehindOnFailure(t *testing.T) {
	directory := t.TempDir()
	store := New(directory)
	broken := errors.New("connection lost")

	_, err := store.Put(context.Background(), document.Blob{
		Content: io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(broken)),
	})
	if !errors.Is(err, broken) {
		t.Fatalf("Put() error = %v, want %v", err, broken)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err = store.Put(
		ctx,
		document.Blob{Content: strings.NewReader("complete")},
	); !errors.Is(
		err,
		context.Canceled,
	) {
		t.Fatalf("Put() error = %v, want canceled", err)
	}

	if found := files(t, directory); len(found) != 0 {
		t.Fatalf("files left: %v", found)
	}
}

// While content arrives, only a temporary file exists and Open refuses its name.
func TestPutHidesUnfinishedContent(t *testing.T) {
	directory := t.TempDir()
	store := New(directory)
	reader, writer := io.Pipe()
	done := make(chan error, 1)

	go func() {
		_, err := store.Put(context.Background(), document.Blob{Content: reader})
		done <- err
	}()

	if _, err := writer.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}

	found := files(t, directory)
	if len(found) != 1 || !strings.HasPrefix(filepath.Base(found[0]), ".tmp-") {
		t.Fatalf("files during the write = %v", found)
	}

	key, err := filepath.Rel(directory, found[0])
	if err != nil {
		t.Fatal(err)
	}

	if _, err = store.Open(context.Background(), key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unfinished content opened: %v", err)
	}

	_ = writer.Close()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestOpenNeverLeavesTheDirectory(t *testing.T) {
	parent := t.TempDir()
	directory := filepath.Join(parent, "files")
	secret := filepath.Join(parent, "secret")
	name := strings.Repeat("a", 32)

	if err := os.MkdirAll(filepath.Join(directory, "2026/01"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(parent, "outside"), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{secret, filepath.Join(parent, "outside", name)} {
		if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	store := New(directory)

	for _, key := range []string{
		"", ".", "..", "../secret", "2026/01/01/../../../../secret", secret,
		`..\secret`, "2026/01/01/" + name + "/..", "2026/01/01/" + name + "\n", "2026/01/01/" + name,
	} {
		if _, err := store.Open(context.Background(), key); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Open(%q) error = %v, want not found", key, err)
		}
	}

	// A well-formed key whose directory or file is a link to the outside.
	if err := os.Symlink(filepath.Join(parent, "outside"), filepath.Join(directory, "2026/01/02")); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(directory, "2026/01/03"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(secret, filepath.Join(directory, "2026/01/03", name)); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"2026/01/02/" + name, "2026/01/03/" + name} {
		if content, err := store.Open(context.Background(), key); err == nil {
			_ = content.Close()

			t.Errorf("Open(%q) followed a link outside the directory", key)
		}
	}
}

func TestCheckCreatesTheDirectoryAndReportsAnUnusableOne(t *testing.T) {
	parent := t.TempDir()
	directory := filepath.Join(parent, "data", "files")

	if err := New(directory).Check(); err != nil {
		t.Fatal(err)
	}

	if found := files(t, directory); len(found) != 0 {
		t.Fatalf("Check() left %v", found)
	}

	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := New(file).Check(); err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("Check() on a file = %v", err)
	}

	if os.Geteuid() == 0 {
		return // root ignores permissions
	}

	//nolint:gosec // G302: a directory needs the execute bit.
	if err := os.Chmod(directory, 0o500); err != nil {
		t.Fatal(err)
	}

	if err := New(directory).Check(); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Check() on a read-only directory = %v", err)
	}

	if _, err := New(directory).Put(
		context.Background(), document.Blob{Content: strings.NewReader("content")},
	); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Put() in a read-only directory = %v", err)
	}
}
