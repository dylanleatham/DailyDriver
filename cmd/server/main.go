// Command server runs the dailydriver service. It listens on PORT (default
// 8080) and stops gracefully on an interrupt or SIGTERM. The migrate
// subcommand applies the migrations and exits; healthcheck probes /readyz.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/db"
	"github.com/dylanleatham/DailyDriver/internal/photos"
	"github.com/dylanleatham/DailyDriver/internal/server"
	"github.com/dylanleatham/DailyDriver/internal/telemetry"
	"github.com/jackc/pgx/v5/pgxpool"
)

// service is the name the service reports in its traces and its API.
const service = "dailydriver"

// version is the build's version: go build -ldflags "-X main.version=v1.2.3".
var version = "dev"

// shutdownTimeout is how long in-flight requests get to finish on shutdown.
const shutdownTimeout = 10 * time.Second

// zone is the time zone that defines the day boundary.
var zone = catalog.Zone

// migrateRetry is how long the background migrator waits between attempts.
const migrateRetry = 2 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := dispatch(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// dispatch runs the subcommand named by args, or the server when there is none.
func dispatch(ctx context.Context, args []string, out io.Writer) error {
	port := cmp.Or(os.Getenv("PORT"), "8080")
	switch {
	case len(args) > 0 && args[0] == "migrate":
		return migrate(ctx, out, os.Getenv("DATABASE_URL"))
	case len(args) > 0 && args[0] == "healthcheck":
		return healthcheck(ctx, "http://127.0.0.1:"+port+"/readyz")
	default:
		return run(ctx, ":"+port)
	}
}

// migrate applies the pending migrations once and reports how many.
func migrate(ctx context.Context, out io.Writer, databaseURL string) error {
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := db.Up(ctx, pool)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "applied %d migrations\n", n)
	return err
}

// healthcheck GETs url and succeeds only on a 200.
func healthcheck(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// The URL is the service's own loopback endpoint, never user input.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil) // #nosec G704
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req) // #nosec G704
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: %s answered %d", url, resp.StatusCode)
	}
	return nil
}

// run listens on addr at once, applies the migrations in the background and
// serves until ctx is done.
func run(ctx context.Context, addr string) error {
	loc, err := catalog.LoadZone(zone)
	if err != nil {
		return err
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}

	var migrated atomic.Bool
	mctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go migrateUntilDone(mctx, pool, &migrated, migrateRetry)

	return serve(ctx, ln, appConfig(pool, &migrated, loc))
}

// appConfig wires the catalog store, the photo store and the web directory.
func appConfig(pool *pgxpool.Pool, migrated *atomic.Bool, loc *time.Location) server.Config {
	return server.Config{
		Service: service,
		Version: version,
		WebDir:  cmp.Or(os.Getenv("WEB_DIR"), "/web"),
		Store: catalog.NewPostgres(pool,
			catalog.WithClock(catalog.SystemClock{}),
			catalog.WithRand(catalog.NewRand()),
			catalog.WithLocation(loc),
		),
		Photos: photos.NewDirStore(cmp.Or(os.Getenv("PHOTO_DIR"), "/data/photos")),
		Ready:  readiness(pool, migrated),
	}
}

// readiness is ready once the migrations are applied and the database answers.
func readiness(pool *pgxpool.Pool, migrated *atomic.Bool) func(context.Context) error {
	return func(ctx context.Context) error {
		if !migrated.Load() {
			return errors.New("migrations not applied")
		}
		return pool.Ping(ctx)
	}
}

// migrateUntilDone calls db.Up until it succeeds or ctx ends, then sets done.
func migrateUntilDone(ctx context.Context, pool *pgxpool.Pool, done *atomic.Bool, every time.Duration) {
	for {
		n, err := db.Up(ctx, pool)
		if err == nil {
			slog.Info("migrations applied", "applied", n)
			done.Store(true)
			return
		}
		slog.Warn("migrations failed, will retry", "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// serve serves the API on ln until ctx is done, then shuts down: it stops
// accepting, lets in-flight requests finish and flushes the traces.
func serve(ctx context.Context, ln net.Listener, cfg server.Config) error {
	stopTelemetry, err := telemetry.Setup(ctx, service, version)
	if err != nil {
		_ = ln.Close()
		return err
	}
	srv := &http.Server{Handler: server.New(cfg), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	slog.Info("listening", "addr", ln.Addr().String(), "version", version)

	select {
	case err := <-errc:
		return errors.Join(err, stopTelemetry(context.WithoutCancel(ctx)))
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return errors.Join(srv.Shutdown(sctx), stopTelemetry(sctx))
}
