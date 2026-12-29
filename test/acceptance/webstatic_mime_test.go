package acceptance_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/server"
)

func webStaticMimeGet(t *testing.T, h http.Handler, path string) (*http.Response, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	res := rec.Result()
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, b
}

func webStaticMimeHandler(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"index.html":             "<!doctype html><title>x</title>",
		"assets/data.unknownext": "hello",
		"assets/app.js":          "console.log('hi');\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return server.New(server.Config{Service: "dailydriver", Version: "test", WebDir: dir})
}

func TestWebStaticUnknownExtensionSniffed(t *testing.T) {
	res, body := webStaticMimeGet(t, webStaticMimeHandler(t), "/assets/data.unknownext")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if string(body) != "hello" {
		t.Fatalf("body = %q, want %q", body, "hello")
	}
	if got := res.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/plain; charset=utf-8", got)
	}
}

func TestWebStaticKnownExtensionType(t *testing.T) {
	res, body := webStaticMimeGet(t, webStaticMimeHandler(t), "/assets/app.js")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if string(body) != "console.log('hi');\n" {
		t.Fatalf("body = %q", body)
	}
	if got := res.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("Content-Type = %q, want text/javascript...", got)
	}
}
