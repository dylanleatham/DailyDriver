package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/dbtest"
	"github.com/dylanleatham/DailyDriver/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
)

// unreachableDB is a URL nothing listens on; opening a pool on it is lazy.
const unreachableDB = "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=1"

func TestAppConfigWiresStores(t *testing.T) {
	t.Setenv("PHOTO_DIR", t.TempDir())
	var migrated atomic.Bool
	cfg := appConfig(nil, &migrated, time.UTC)
	if cfg.Store == nil {
		t.Error("Store is not wired")
	}
	if cfg.Photos == nil {
		t.Error("Photos is not wired")
	}
	if cfg.Ready == nil || cfg.WebDir == "" {
		t.Error("Ready or WebDir is not wired")
	}
}

func TestServeUntilCancelled(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	ctx, cancel := context.WithCancel(context.Background())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, server.Config{Service: service}) }()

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
		if err := serve(context.Background(), ln, server.Config{}); err == nil {
			t.Error("serve on a closed listener returned nil")
		}
	})
	t.Run("bad telemetry settings", func(t *testing.T) {
		t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "novalue")
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		if err := serve(context.Background(), ln, server.Config{}); err == nil {
			t.Error("serve with malformed OTEL_RESOURCE_ATTRIBUTES returned nil")
		}
	})
	t.Run("run serves until cancelled", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("DATABASE_URL", unreachableDB)
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		if err := run(ctx, "127.0.0.1:0"); err != nil {
			t.Errorf("run returned %v after its context ended, want nil", err)
		}
	})
	t.Run("bad address", func(t *testing.T) {
		t.Setenv("DATABASE_URL", unreachableDB)
		if err := run(context.Background(), "127.0.0.1:-1"); err == nil {
			t.Error("run on a bad address returned nil")
		}
	})
	t.Run("missing DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		if err := run(context.Background(), "127.0.0.1:0"); err == nil {
			t.Error("run without DATABASE_URL returned nil")
		}
	})
	t.Run("malformed DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://bad host:x/")
		if err := run(context.Background(), "127.0.0.1:0"); err == nil {
			t.Error("run with a malformed DATABASE_URL returned nil")
		}
	})
}

func TestDispatch(t *testing.T) {
	var out bytes.Buffer
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PORT", "1")
	for _, args := range [][]string{{"migrate"}, {"healthcheck"}, {}} {
		if err := dispatch(context.Background(), args, &out); err == nil {
			t.Errorf("dispatch(%v) returned nil, want an error", args)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	defer srv.Close()

	if err := healthcheck(context.Background(), srv.URL); err != nil {
		t.Errorf("healthcheck on 200 = %v, want nil", err)
	}
	status = http.StatusServiceUnavailable
	if err := healthcheck(context.Background(), srv.URL); err == nil {
		t.Error("healthcheck on 503 returned nil")
	}
	if err := healthcheck(context.Background(), "http://127.0.0.1:1/readyz"); err == nil {
		t.Error("healthcheck on a closed port returned nil")
	}
	if err := healthcheck(context.Background(), "://bad"); err == nil {
		t.Error("healthcheck on a malformed URL returned nil")
	}
}

func TestMigrate(t *testing.T) {
	var out bytes.Buffer
	if err := migrate(context.Background(), &out, ""); err == nil {
		t.Error("migrate without DATABASE_URL returned nil")
	}
	if err := migrate(context.Background(), &out, "postgres://bad host:x/"); err == nil {
		t.Error("migrate with a malformed URL returned nil")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := migrate(ctx, &out, unreachableDB); err == nil {
		t.Error("migrate against an unreachable database returned nil")
	}
}

func TestMigrateTwice(t *testing.T) {
	pool := dbtest.New(t)
	url := pool.Config().ConnString()
	var out bytes.Buffer
	// dbtest already applied everything, so a run applies 0.
	if err := migrate(context.Background(), &out, url); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "applied 0 migrations" {
		t.Errorf("output = %q, want %q", got, "applied 0 migrations")
	}
}

func TestMigrateUntilDone(t *testing.T) {
	pool := dbtest.New(t)
	var done atomic.Bool
	migrateUntilDone(context.Background(), pool, &done, time.Millisecond)
	if !done.Load() {
		t.Error("migrateUntilDone did not set done")
	}
}

func TestMigrateUntilDoneUnreachable(t *testing.T) {
	bad, err := pgxpool.New(context.Background(), unreachableDB)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	var never atomic.Bool
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	migrateUntilDone(ctx, bad, &never, 10*time.Millisecond)
	if never.Load() {
		t.Error("done set although the database is unreachable")
	}

	check := readiness(bad, &never)
	if err := check(context.Background()); err == nil {
		t.Error("readiness before migrations returned nil")
	}
	never.Store(true)
	pctx, pcancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer pcancel()
	if err := check(pctx); err == nil {
		t.Error("readiness with an unreachable database returned nil")
	}
}

func TestRunRejectsUnknownZone(t *testing.T) {
	old := zone
	zone = "Mars/Olympus"
	t.Cleanup(func() { zone = old })
	err := run(context.Background(), "127.0.0.1:0")
	if err == nil || !strings.Contains(err.Error(), "Mars/Olympus") {
		t.Fatalf("run err = %v, want one naming the zone", err)
	}
}
