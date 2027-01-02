# dailydriver

The dailydriver service.

## Run it

```sh
docker compose up
docker compose run --rm populate --provider fixture
```

`docker compose up` starts Postgres and the app on http://localhost:8080. The
second command loads the fixture catalog and its photos. To reset everything
(database and photos), run `docker compose down -v`.

The service listens on `PORT` (default `8080`) and stops gracefully on
SIGTERM. It needs `DATABASE_URL`, and reads `PHOTO_DIR` and `WEB_DIR`.

## Develop

```sh
go build ./...
go vet ./...
gofmt -l .
go test ./...
```

GitHub Actions runs the same checks, lints the Helm chart, builds the
container image and runs the Playwright test in `e2e/` against the Compose
stack on every pull request (`.github/workflows/ci.yml`).

## Layout

- `cmd/server`: the entry point, which wires telemetry and the HTTP server.
- `internal/server`: the HTTP API, including the health endpoints.
- `internal/telemetry`: OpenTelemetry tracing setup.
- `deploy/helm/dailydriver`: the Helm chart.
- `docs/runbook.md`: how to operate the service.

## Endpoints

- `GET /api/today`, `POST /api/today/learned`, `GET /api/garage`: the API.
- `GET /api/garage` takes optional `sort` (`recent`, `oldest`, `az`) and
  `brand`. It returns `{total_cars, cars, brands, learned_count,
  catalog_count, first_learned_at}`. `total_cars` is the size of the whole
  catalog, learned or not. `cars` is never null. Each car is `{id, name, brand,
  year_introduced, photo_url, learned_at, is_extra, extra}`; `extra` repeats
  `is_extra`.
- `GET /photos/{key}`: a car photo.
- `GET /healthz`: liveness.
- `GET /readyz`: readiness (200 once migrations are applied and Postgres
  answers).
- Any other `GET`: the built front end, with `index.html` as the fallback.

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
