package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeUntilCancelled(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	ctx, cancel := context.WithCancel(context.Background())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln) }()

	resp, err := http.Get("http://" + ln.Addr().String() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ok\n" {
		t.Errorf("GET /healthz = %d %q", resp.StatusCode, body)
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("serve returned %v after cancel, want nil", err)
	}
}

func TestRunAndServe(t *testing.T) {
	t.Run("closed listener", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_ = ln.Close()
		if err := serve(context.Background(), ln); err == nil {
			t.Error("serve on a closed listener returned nil")
		}
	})
	t.Run("bad telemetry settings", func(t *testing.T) {
		t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "novalue")
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		if err := serve(context.Background(), ln); err == nil {
			t.Error("serve with malformed OTEL_RESOURCE_ATTRIBUTES returned nil")
		}
	})
	t.Run("run serves until cancelled", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if err := run(ctx, "127.0.0.1:0"); err != nil {
			t.Errorf("run returned %v after its context ended, want nil", err)
		}
	})
	t.Run("bad address", func(t *testing.T) {
		if err := run(context.Background(), "127.0.0.1:-1"); err == nil {
			t.Error("run on a bad address returned nil")
		}
	})
}
