// Package document defines ports for storing document content.
package document

import (
	"context"
	"io"
)

// Blob is document content to store.
type Blob struct {
	Content     io.Reader
	Filename    string
	ContentType string
}

// StoredBlob identifies content stored by a BlobStore.
type StoredBlob struct {
	Key    string
	Size   int64
	SHA256 string
}

// BlobStore stores and opens document content.
type BlobStore interface {
	Put(context.Context, Blob) (StoredBlob, error)
	Open(context.Context, string) (io.ReadCloser, error)
}

// StoreProvider returns the currently configured BlobStore.
type StoreProvider interface {
	Store(context.Context) (BlobStore, error)
}
