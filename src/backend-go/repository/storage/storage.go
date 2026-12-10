// Package storage keeps file bytes outside Postgres, in an S3-compatible
// bucket (MinIO, PRD p.13, decision D-010): class materials now, task
// images with the editor (D-009). Postgres keeps only the metadata and the
// object key.
package storage

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound is a key with no object behind it.
var ErrNotFound = errors.New("storage: object not found")

// Object is a stored file opened for reading. The caller closes Body.
type Object struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
}

// Store is the bucket the API writes to. Keys are slash-separated paths,
// e.g. materials/<class_id>/<material_id>.
type Store interface {
	// Put stores size bytes read from r under key, replacing any object
	// already there.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Get opens the object, or returns ErrNotFound.
	Get(ctx context.Context, key string) (*Object, error)
	// Copy makes a new object at dst with src's bytes and content type,
	// inside the bucket (nothing passes through the API). ErrNotFound when
	// src is missing. A copied class gets its own objects this way (PRD
	// p.36: it keeps its files when the source's are deleted).
	Copy(ctx context.Context, src, dst string) error
	// Delete removes the object; a missing one is not an error.
	Delete(ctx context.Context, key string) error
	// Ready reports whether the bucket can be reached.
	Ready(ctx context.Context) error
}
