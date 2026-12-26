package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/photos"
)

func TestPhotos(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.png"), []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := New(Config{Photos: photos.NewDirStore(dir)})
	if status, body := get(t, h, http.MethodGet, "/photos/a.png"); status != 200 || body != "PNGDATA" {
		t.Errorf("got %d %q", status, body)
	}
	for _, p := range []string{"/photos/missing.png", "/photos/a.gif", "/photos/%2e%2e%2fa.png", "/photos/..%5ca.png"} {
		if status, _ := get(t, h, http.MethodGet, p); status != 404 {
			t.Errorf("%s = %d, want 404", p, status)
		}
	}
}
