package server

import (
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// mountWeb registers the static front end with an index.html fallback.
// /api/ paths never reach the fallback: unknown ones are a JSON 404.
func mountWeb(mux *http.ServeMux, cfg Config) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"not found"}}` + "\n"))
			return
		}
		serveWeb(w, r, cfg.WebDir)
	})
}

// contentTypes overrides the system MIME table, which may lack these types.
var contentTypes = map[string]string{
	".woff2": "font/woff2",
}

func serveWeb(w http.ResponseWriter, r *http.Request, dir string) {
	if dir == "" {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }()

	rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if rel != "" {
		if f, err := root.Open(rel); err == nil {
			defer func() { _ = f.Close() }()
			if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() {
				ext := path.Ext(rel)
				ct, ok := contentTypes[ext]
				if !ok {
					ct = mime.TypeByExtension(ext)
				}
				if ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				http.ServeContent(w, r, rel, fi.ModTime(), f)
				return
			}
		}
	}
	if strings.HasPrefix(rel, "assets/") {
		http.NotFound(w, r)
		return
	}
	f, err := root.Open("index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, f)
}
