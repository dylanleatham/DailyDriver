package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/dylanleatham/DailyDriver/internal/photos"
)

// rejectTraversal answers 404 to a request under /photos/ whose key, once
// decoded, is not a single path segment: it holds a separator, a backslash, a
// NUL or is a dot segment. The router would otherwise clean such a path and
// answer with something other than a photo.
func rejectTraversal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, ok := strings.CutPrefix(r.URL.Path, "/photos/"); ok {
			if strings.ContainsAny(rest, "/\\\x00") || rest == "." || rest == ".." {
				http.NotFound(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// mountPhotos registers GET /photos/{key}.
func mountPhotos(mux *http.ServeMux, cfg Config) {
	mux.HandleFunc("GET /photos/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		if cfg.Photos == nil || !photos.ValidKey(key) {
			http.NotFound(w, r)
			return
		}
		f, mod, err := cfg.Photos.Open(r.Context(), key)
		if err != nil {
			if errors.Is(err, photos.ErrNotFound) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = f.Close() }()
		w.Header().Set("Content-Type", photos.ContentType(key))
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, key, mod, f)
	})
}
