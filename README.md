# dailydriver

The dailydriver service.

## Run it

```sh
go run ./cmd/server
curl localhost:8080/healthz
```

The service listens on `PORT` (default `8080`) and stops gracefully on
SIGTERM.

## Develop

```sh
go build ./...
go vet ./...
gofmt -l .
go test ./...
```

GitHub Actions runs the same checks, lints the Helm chart and builds the
container image on every pull request (`.github/workflows/ci.yml`).

## Layout

- `cmd/server`: the entry point, which wires telemetry and the HTTP server.
- `internal/server`: the HTTP API, including the health endpoints.
- `internal/telemetry`: OpenTelemetry tracing setup.
- `deploy/helm/dailydriver`: the Helm chart.
- `docs/runbook.md`: how to operate the service.

## Endpoints

- `GET /`: the service's name and version, as JSON.
- `GET /healthz`: liveness.
- `GET /readyz`: readiness.

## Observability

Traces use OpenTelemetry. Set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP/HTTP
collector, such as `http://localhost:4318`, to export them; without it, spans
are recorded but not sent. `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES`
work as the OpenTelemetry specification describes.

## Deploy

```sh
docker build --tag dailydriver:0.1.0 .
kind load docker-image dailydriver:0.1.0
helm upgrade --install dailydriver deploy/helm/dailydriver
```
