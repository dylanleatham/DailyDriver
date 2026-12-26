package photos

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestValidKey(t *testing.T) {
	for key, want := range map[string]bool{
		"a-0123456789ab.png": true, "x.JPG": true, "x.webp": true,
		"": false, "../x.png": false, "a/b.png": false, `a\b.png`: false,
		"a..png": false, "x.gif": false, "x": false, ".png": false,
	} {
		if got := ValidKey(key); got != want {
			t.Errorf("ValidKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestDirStore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d.png"), 0o750); err != nil {
		t.Fatal(err)
	}
	s := NewDirStore(dir)
	f, _, err := s.Open(t.Context(), "a.png")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "png" {
		t.Errorf("body = %q", b)
	}
	for _, k := range []string{"missing.png", "d.png", "../a.png", "a.gif"} {
		if _, _, err := s.Open(t.Context(), k); !errors.Is(err, ErrNotFound) {
			t.Errorf("Open(%q) err = %v, want ErrNotFound", k, err)
		}
	}
}
