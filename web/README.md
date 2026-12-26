# dailydriver-web

The Daily Driver front end: a React and TypeScript app built by Vite. The Go
service serves the build from `WEB_DIR` (`/web` in the container image).

## Run it

```sh
pnpm install --frozen-lockfile
pnpm run build
```

`pnpm run dev` starts the Vite dev server, which proxies `/api` and `/photos`
to http://localhost:8080 (the app, for example from `docker compose up`).

## Develop

```sh
pnpm run typecheck
pnpm run lint
pnpm run format
pnpm test
```

GitHub Actions runs the same checks on every pull request
(`.github/workflows/ci.yml`).

## Layout

- `index.html`: the page, which loads `src/main.tsx`.
- `src/`: the app and its pages.
- `test/`: the tests, run with Vitest.
- `e2e/` at the repo's root: end-to-end tests of the running app, run with Playwright.

## Deploy

The root `Dockerfile` builds this app into the one container image.
