// Package photos serves car photos from a store keyed by file name.
package photos

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound means the key is invalid or no photo has it.
var ErrNotFound = errors.New("photos: not found")

// Store opens photos by key.
type Store interface {
	Open(ctx context.Context, key string) (r io.ReadSeekCloser, modTime time.Time, err error)
}
