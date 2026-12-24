package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestSetupExportsSpans(t *testing.T) {
	var posts atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/traces" {
			posts.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	ctx := context.Background()
	shutdown, err := Setup(ctx, "test-service", "v1")
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(ctx, "work")
	span.End()
	if err := shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if posts.Load() == 0 {
		t.Error("no spans reached the collector")
	}
}

func TestSetup(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{"no endpoint records spans only", nil, false},
		{"resource attributes from the environment", map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "deployment.environment=dev"}, false},
		{"malformed resource attributes", map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "novalue"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			ctx := context.Background()
			shutdown, err := Setup(ctx, "test-service", "v1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("Setup() error = %v, want error %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			_, span := otel.Tracer("test").Start(ctx, "work")
			if !span.SpanContext().IsValid() {
				t.Error("span has no valid trace context")
			}
			span.End()
			if err := shutdown(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}
