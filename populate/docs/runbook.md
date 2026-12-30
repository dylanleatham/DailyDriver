# dailydriver-populate runbook

How to operate dailydriver-populate in production. Keep it current: the person reading
it may be paged at 3 a.m. and new to the service.

## Service overview

- **What it does:** The dailydriver-populate service.
- **Owners:** @dylanleatham
- **Dependencies:** none yet. List each upstream service and data store, and
  what happens to dailydriver-populate when it is down.

## Health and telemetry

- Liveness: `GET /healthz`. Readiness: `GET /readyz`.
- Traces: OpenTelemetry, exported over OTLP/HTTP to the endpoint in the Helm
  value `otel.endpoint`. Service name: `dailydriver-populate`.
- Dashboards: link them here.

## Alerts

For each alert: what it means, how bad it is, and the first thing to check.

## Common tasks

### Deploy

```sh
helm upgrade --install dailydriver-populate deploy/helm/dailydriver-populate --set image.tag=<version>
```

### Roll back

```sh
helm history dailydriver-populate
helm rollback dailydriver-populate <revision>
```

### Scale

```sh
kubectl scale deployment/dailydriver-populate --replicas=<n>
```

### Choose the photo store

Pass exactly one of `--photo-dir` (`PHOTO_DIR`) or `--photo-bucket`
(`PHOTO_BUCKET`). Both or neither exits 2 before anything is opened. The bucket
store uses Application Default Credentials. Photos are keyed
`<64 hex sha256>.<jpg|png|webp>`; rerunning overwrites the same key harmlessly,
and old-format files left behind after the key change are harmless. A storage
error aborts the run with exit 1 and no car row is written for it.

## Troubleshooting

### Pods are not ready

1. `kubectl describe pod -l app.kubernetes.io/name=dailydriver-populate` for events.
2. `kubectl logs -l app.kubernetes.io/name=dailydriver-populate` for startup errors.
3. Check the readiness probe: `kubectl port-forward` to the pod, then
   `curl localhost:8080/readyz`.

## Escalation

Who to contact when this runbook does not resolve the problem.
