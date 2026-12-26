package server

import (
	"errors"
	"net/http"

	"github.com/dylanleatham/DailyDriver/internal/photos"
)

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
