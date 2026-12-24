# dailydriver-populate

The dailydriver-populate service.

## Run it

```sh
uv run python -m dailydriver_populate
curl localhost:8080/healthz
```

The service listens on `PORT` (default `8080`) and stops gracefully on
SIGTERM. [uv](https://docs.astral.sh/uv/) installs the Python version in
`.python-version` and the packages `uv.lock` pins.

## Develop

```sh
uv run ruff check
uv run ruff format --check
uv run mypy .
uv run pytest --cov=.
```

GitHub Actions runs the same checks, lints the Helm chart and builds the
container image on every pull request (`.github/workflows/ci.yml`).

## Layout

- `dailydriver_populate/__main__.py`: the entry point, which wires telemetry and the
  HTTP server.
- `dailydriver_populate/server.py`: the HTTP API, including the health endpoints.
- `dailydriver_populate/telemetry.py`: OpenTelemetry tracing setup.
- `tests/`: the tests, run with pytest.
- `deploy/helm/dailydriver-populate`: the Helm chart.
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
docker build --tag dailydriver-populate:0.1.0 .
kind load docker-image dailydriver-populate:0.1.0
helm upgrade --install dailydriver-populate deploy/helm/dailydriver-populate
```
