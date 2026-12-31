// Package document defines ports for storing document content.
package document

import (
	"context"
	"io"
)

// Backends that can hold a blob. The values are stored with each attachment.
const (
	BackendDisk = "disk"
	BackendS3   = "s3"
)

// Blob is document content to store.
type Blob struct {
	Content     io.Reader
	Filename    string
	ContentType string
}

// StoredBlob identifies content stored by a BlobStore.
type StoredBlob struct {
	// Backend is the store that holds the content: a key only means something there.
	Backend string
	Key     string
	Size    int64
	SHA256  string
}

// BlobStore stores and opens document content.
type BlobStore interface {
	Put(context.Context, Blob) (StoredBlob, error)
	Open(context.Context, string) (io.ReadCloser, error)
}

// StoreProvider gives access to the configured stores.
type StoreProvider interface {
	// Store returns the store that receives new content.
	Store(context.Context) (BlobStore, error)
	// StoreFor returns the store of content written earlier, which may differ
	// from the one that receives new content.
	StoreFor(ctx context.Context, backend string) (BlobStore, error)
}
