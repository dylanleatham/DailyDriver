# dailydriver-web

The dailydriver-web web front end.

## Run it

```sh
pnpm install --frozen-lockfile
pnpm run build
python3 -m http.server 8080
```

Then open http://localhost:8080. Any static file server works: the app is
`index.html` and the JavaScript TypeScript compiles into `dist/`.

## Develop

```sh
pnpm run typecheck
pnpm run lint
pnpm run format
pnpm test
```

GitHub Actions runs the same checks, lints the Helm chart and builds the
container image on every pull request (`.github/workflows/ci.yml`).

## Layout

- `index.html`: the page, which loads `dist/main.js`.
- `src/main.ts`: the entry point, which renders the app into the page.
- `src/app.ts`: the app, written against a small interface so tests need no
  browser.
- `test/`: the tests, run with Vitest.
- `e2e/` at the repo's root: end-to-end tests of the running app, run with Playwright.
- `nginx.conf`: how the container serves the app, including the health
  endpoints.
- `deploy/helm/dailydriver-web`: the Helm chart.
- `docs/runbook.md`: how to operate the app.

## Deploy

```sh
docker build --tag dailydriver-web:0.1.0 .
kind load docker-image dailydriver-web:0.1.0
helm upgrade --install dailydriver-web deploy/helm/dailydriver-web
```

The container serves the app with nginx on port 8080, as a non-root user;
`GET /healthz` and `GET /readyz` answer the Kubernetes probes.
