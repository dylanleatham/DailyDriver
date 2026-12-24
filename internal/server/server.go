// Package server is the service's HTTP API.
package server

import (
	"encoding/json"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Info is what GET / returns.
type Info struct {
	Service string `json:"service"`
	Version string `json:"version"`
}

// New returns the service's HTTP handler. Every request gets a span,
// joined to the caller's trace when the request carries one.
func New(service, version string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", ok)
	mux.HandleFunc("GET /readyz", ok)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Info{Service: service, Version: version})
	})
	return otelhttp.NewHandler(mux, service)
}

// ok answers the liveness and readiness probes.
func ok(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
