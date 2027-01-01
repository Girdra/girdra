// Package disk stores document content in a local directory.
package disk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
)

const (
	directoryMode = 0o700
	fileMode      = 0o600
)

// keyPattern is the exact shape of document.NewKey. Anything else was not written here.
var keyPattern = regexp.MustCompile(`^[0-9]{4}/[0-9]{2}/[0-9]{2}/[0-9a-f]{32}$`)

// BlobStore stores document blobs below one directory. Every access goes through
// os.Root, so neither a key nor a symbolic link can reach a file outside it.
type BlobStore struct{ directory string }

func New(directory string) *BlobStore { return &BlobStore{directory: directory} }

// Check creates the directory if needed and proves that it accepts a file.
func (s *BlobStore) Check() error {
	if err := s.check(); err != nil {
		return fmt.Errorf("attachment directory %q is not writable: %w", s.directory, err)
	}

	return nil
}

func (s *BlobStore) check() error {
	if err := os.MkdirAll(s.directory, directoryMode); err != nil {
		return err
	}

	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return err
	}

	defer func() { _ = root.Close() }()

	name := temporaryName()

	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}

	_, writeErr := file.WriteString("girdra")

	return errors.Join(writeErr, file.Close(), root.Remove(name))
}

// Put streams the blob to a temporary file next to its destination and renames it
// once it is safely on disk: a key never designates partial content.
func (s *BlobStore) Put(ctx context.Context, blob document.Blob) (document.StoredBlob, error) {
	key, err := document.NewKey()
	if err != nil {
		return document.StoredBlob{}, fmt.Errorf("generate storage key: %w", err)
	}

	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return document.StoredBlob{}, fmt.Errorf("open attachment directory: %w", err)
	}

	defer func() { _ = root.Close() }()

	directory := path.Dir(key)
	if err := root.MkdirAll(directory, directoryMode); err != nil {
		return document.StoredBlob{}, fmt.Errorf("create attachment directory: %w", err)
	}

	temporary := path.Join(directory, temporaryName())

	size, sum, err := write(ctx, root, temporary, blob.Content)
	if err == nil {
		err = root.Rename(temporary, key)
	}

	if err != nil {
		return document.StoredBlob{}, errors.Join(
			fmt.Errorf("write attachment: %w", err),
			removeIfPresent(root, temporary),
		)
	}

	// The new directory entries must survive a power cut too.
	for ; ; directory = path.Dir(directory) {
		if err := syncDirectory(root, directory); err != nil {
			return document.StoredBlob{}, errors.Join(
				fmt.Errorf("sync attachment directory: %w", err),
				removeIfPresent(root, key),
			)
		}

		if directory == "." {
			break
		}
	}

	return document.StoredBlob{Backend: document.BackendDisk, Key: key, Size: size, SHA256: sum}, nil
}

func write(ctx context.Context, root *os.Root, name string, content io.Reader) (int64, string, error) {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return 0, "", err
	}

	hash := sha256.New()

	size, err := io.Copy(io.MultiWriter(file, hash), content)
	if err == nil {
		err = ctx.Err()
	}

	if err == nil {
		err = file.Sync()
	}

	return size, hex.EncodeToString(hash.Sum(nil)), errors.Join(err, file.Close())
}

func syncDirectory(root *os.Root, name string) error {
	directory, err := root.Open(name)
	if err != nil {
		return err
	}

	return errors.Join(directory.Sync(), directory.Close())
}

func removeIfPresent(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// temporaryName never matches keyPattern, so Open cannot serve an unfinished file.
func temporaryName() string { return ".tmp-" + rand.Text() }

// Open returns a streaming reader over the stored file.
func (s *BlobStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if !keyPattern.MatchString(key) {
		return nil, domain.ErrNotFound
	}

	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return nil, fmt.Errorf("open attachment directory: %w", err)
	}

	defer func() { _ = root.Close() }()

	info, err := root.Stat(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, domain.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, domain.ErrNotFound
	}

	file, err := root.Open(key)
	if err != nil {
		return nil, fmt.Errorf("read attachment: %w", err)
	}

	return file, nil
}

var _ document.BlobStore = (*BlobStore)(nil)
