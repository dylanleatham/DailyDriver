# dailydriver-web runbook

How to operate the dailydriver-web web front end in production. Keep it current:
the person reading it may be paged at 3 a.m. and new to the app.

## Service overview

- **What it does:** The dailydriver-web web front end.
- **Owners:** @dylanleatham
- **Dependencies:** none yet. List each API the app calls, and what users
  see when it is down.

## Health and logs

- Liveness: `GET /healthz`. Readiness: `GET /readyz`. nginx answers both.
- Logs: nginx's access and error logs, on the container's output.
- Dashboards: link them here.

## Alerts

For each alert: what it means, how bad it is, and the first thing to check.

## Common tasks

### Deploy

```sh
helm upgrade --install dailydriver-web deploy/helm/dailydriver-web --set image.tag=<version>
```

### Roll back

```sh
helm history dailydriver-web
helm rollback dailydriver-web <revision>
```

### Scale

```sh
kubectl scale deployment/dailydriver-web --replicas=<n>
```

## Troubleshooting

### Pods are not ready

1. `kubectl describe pod -l app.kubernetes.io/name=dailydriver-web` for events.
2. `kubectl logs -l app.kubernetes.io/name=dailydriver-web` for nginx errors.
3. Check the readiness probe: `kubectl port-forward` to the pod, then
   `curl localhost:8080/readyz`.

## Escalation

Who to contact when this runbook does not resolve the problem.
