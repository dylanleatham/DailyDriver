package acceptance_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/server"
)

func TestWoff2ServedWithFontContentType(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>x</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []byte{0x77, 0x4F, 0x46, 0x32, 0x00, 0x01, 0x00, 0x00, 0xDE, 0xAD, 0xBE, 0xEF, 0x00, 0xFF, 0x10}
	if err := os.WriteFile(filepath.Join(dir, "assets", "barlow-400.woff2"), want, 0o644); err != nil {
		t.Fatal(err)
	}
	h := server.New(server.Config{Service: "dailydriver", Version: "test", WebDir: dir})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/barlow-400.woff2", nil))
	res := rec.Result()
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "font/woff2" {
		t.Fatalf("Content-Type = %q, want font/woff2", got)
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("body = %x, want %x", body, want)
	}
}
