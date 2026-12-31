package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWeb(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "INDEX", "assets/a.js": "JS"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := New(Config{WebDir: dir})
	for _, tt := range []struct {
		path   string
		status int
		body   string
	}{
		{"/", 200, "INDEX"},
		{"/garage", 200, "INDEX"},
		{"/assets/a.js", 200, "JS"},
		{"/assets/missing.js", 404, ""},
		{"/api/nope", 404, ""},
		{"/api/", 404, ""},
		{"/../../etc/passwd", 200, "INDEX"},
	} {
		status, body := get(t, h, http.MethodGet, tt.path)
		if status != tt.status || (tt.body != "" && body != tt.body) {
			t.Errorf("%s = %d %q", tt.path, status, body)
		}
		if tt.path[:min(5, len(tt.path))] == "/api/" && body == "INDEX" {
			t.Errorf("%s reached the fallback", tt.path)
		}
	}
	if status, _ := get(t, h, http.MethodPost, "/garage"); status != 405 {
		t.Errorf("POST /garage = %d, want 405", status)
	}
	if status, _ := get(t, New(Config{WebDir: t.TempDir()}), http.MethodGet, "/"); status != 404 {
		t.Errorf("no index.html = %d, want 404", status)
	}
}

func TestWebWoff2ContentType(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f.woff2"), []byte("FONT"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := New(Config{WebDir: dir})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/f.woff2", nil))
	if got := rec.Header().Get("Content-Type"); got != "font/woff2" {
		t.Errorf("Content-Type = %q, want font/woff2", got)
	}
}
