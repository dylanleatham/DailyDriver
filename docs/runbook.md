# dailydriver runbook

How to operate dailydriver in production. Keep it current: the person reading
it may be paged at 3 a.m. and new to the service.

## Service overview

- **What it does:** The dailydriver service.
- **Owners:** @dylanleatham
- **Dependencies:**
  - Postgres (`DATABASE_URL`): the catalog and learning history. While it is
    down, `/healthz` stays 200, `/readyz` answers 503, and `/api/*` answers
    500.
  - The photo volume (`PHOTO_DIR`, `/data/photos`): car photos. While it is
    missing or empty, `/photos/{key}` answers 404 and the rest keeps working.

## Health and telemetry

- Liveness: `GET /healthz`, always 200 while the process runs.
- Readiness: `GET /readyz`, 200 only after migrations are applied and Postgres
  answers a ping; otherwise 503. The server listens before the database is
  reachable and retries migrations every 2 s, so it recovers on its own.
- Traces: OpenTelemetry, exported over OTLP/HTTP to the endpoint in the Helm
  value `otel.endpoint`. Service name: `dailydriver`.
- Dashboards: link them here.

## Alerts

For each alert: what it means, how bad it is, and the first thing to check.

## Common tasks

### Deploy

```sh
helm upgrade --install dailydriver deploy/helm/dailydriver --set image.tag=<version>
```

### Roll back

```sh
helm history dailydriver
helm rollback dailydriver <revision>
```

### Scale

```sh
kubectl scale deployment/dailydriver --replicas=<n>
```

## Troubleshooting

### Pods are not ready

1. `kubectl describe pod -l app.kubernetes.io/name=dailydriver` for events.
2. `kubectl logs -l app.kubernetes.io/name=dailydriver` for startup errors.
3. Check the readiness probe: `kubectl port-forward` to the pod, then
   `curl localhost:8080/readyz`.

## Escalation

Who to contact when this runbook does not resolve the problem.
