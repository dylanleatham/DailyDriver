// Package server is the service's HTTP API.
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/photos"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// readyTimeout bounds the readiness check.
const readyTimeout = 2 * time.Second

// Config is what the handler needs.
type Config struct {
	Service, Version string
	Store            catalog.Store
	Photos           photos.Store
	WebDir           string
	// Ready reports whether the service can take traffic. Nil means ready.
	Ready func(ctx context.Context) error
}

// New returns the service's HTTP handler. Every request gets a span,
// joined to the caller's trace when the request carries one.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", ok)
	mux.HandleFunc("GET /readyz", ready(cfg.Ready))
	mountAPI(mux, cfg)
	mountPhotos(mux, cfg)
	mountWeb(mux, cfg)
	return otelhttp.NewHandler(rejectTraversal(mux), cfg.Service)
}

// ok answers the liveness probe.
func ok(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// ready answers the readiness probe: 200 when check is nil or passes within
// readyTimeout, 503 otherwise.
func ready(check func(ctx context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
			defer cancel()
			if err := check(ctx); err != nil {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("not ready\n"))
				return
			}
		}
		ok(w, r)
	}
}
