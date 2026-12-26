// Package photos serves car photos from a store keyed by file name.
package photos

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

// ErrNotFound means the key is invalid or no photo has it.
var ErrNotFound = errors.New("photos: not found")

// Store opens photos by key.
type Store interface {
	Open(ctx context.Context, key string) (r io.ReadSeekCloser, modTime time.Time, err error)
}

var keyRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9]+)?$`)

// ContentType returns the media type for a key's extension, or "" if the
// extension is not allowed.
func ContentType(key string) string {
	switch strings.ToLower(path.Ext(key)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	}
	return ""
}

// ValidKey reports whether key is a flat file name with an allowed extension.
func ValidKey(key string) bool {
	return len(key) <= 200 && keyRE.MatchString(key) && ContentType(key) != ""
}

// DirStore serves photos from one flat directory.
type DirStore struct{ dir string }

// NewDirStore returns a store over dir.
func NewDirStore(dir string) *DirStore { return &DirStore{dir: dir} }

// Open opens the photo with the given key. It never opens anything outside
// the store's directory.
func (d *DirStore) Open(_ context.Context, key string) (io.ReadSeekCloser, time.Time, error) {
	if !ValidKey(key) {
		return nil, time.Time{}, ErrNotFound
	}
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return nil, time.Time{}, ErrNotFound
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(key)
	if err != nil {
		return nil, time.Time{}, ErrNotFound
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, time.Time{}, ErrNotFound
	}
	return f, fi.ModTime(), nil
}
