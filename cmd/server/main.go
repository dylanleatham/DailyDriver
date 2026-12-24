// Command server runs the dailydriver service. It listens on PORT (default
// 8080) and stops gracefully on an interrupt or SIGTERM.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/server"
	"github.com/dylanleatham/DailyDriver/internal/telemetry"
)

// service is the name the service reports in its traces and its API.
const service = "dailydriver"

// version is the build's version: go build -ldflags "-X main.version=v1.2.3".
var version = "dev"

// shutdownTimeout is how long in-flight requests get to finish on shutdown.
const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, ":"+cmp.Or(os.Getenv("PORT"), "8080"))
	stop()
	if err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// run listens on addr and serves until ctx is done.
func run(ctx context.Context, addr string) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return serve(ctx, ln)
}

// serve serves the API on ln until ctx is done, then shuts down: it stops
// accepting, lets in-flight requests finish and flushes the traces.
func serve(ctx context.Context, ln net.Listener) error {
	stopTelemetry, err := telemetry.Setup(ctx, service, version)
	if err != nil {
		_ = ln.Close()
		return err
	}
	srv := &http.Server{Handler: server.New(service, version), ReadHeaderTimeout: 10 * time.Second}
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
