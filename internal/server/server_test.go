package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func get(t *testing.T, h http.Handler, method, path string) (int, string) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestRoutes(t *testing.T) {
	h := New(Config{Service: "test-service", Version: "v1"})
	tests := []struct {
		method, path string
		wantStatus   int
		wantBody     string
	}{
		{http.MethodGet, "/healthz", http.StatusOK, "ok\n"},
		{http.MethodGet, "/readyz", http.StatusOK, "ok\n"},
		{http.MethodGet, "/", http.StatusNotFound, ""},
		{http.MethodGet, "/missing", http.StatusNotFound, ""},
		{http.MethodPost, "/healthz", http.StatusMethodNotAllowed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			status, body := get(t, h, tt.method, tt.path)
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if tt.wantBody != "" && body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestReadyz(t *testing.T) {
	fail := New(Config{Ready: func(context.Context) error { return errors.New("down") }})
	if status, body := get(t, fail, http.MethodGet, "/readyz"); status != http.StatusServiceUnavailable || body != "not ready\n" {
		t.Errorf("failing readyz = %d %q", status, body)
	}
	pass := New(Config{Ready: func(context.Context) error { return nil }})
	if status, body := get(t, pass, http.MethodGet, "/readyz"); status != http.StatusOK || body != "ok\n" {
		t.Errorf("passing readyz = %d %q", status, body)
	}
	if status, _ := get(t, fail, http.MethodGet, "/healthz"); status != http.StatusOK {
		t.Errorf("healthz while not ready = %d, want 200", status)
	}
}
