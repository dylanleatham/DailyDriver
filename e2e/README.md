# End-to-end tests

These tests drive the running app the way a user does, in a browser and over
HTTP. They go in `tests/`, one file per part of the app.

Start a fresh stack and load the fixture catalog (the test learns a car, so
reset with `docker compose down -v` first):

```sh
docker compose up -d --wait
docker compose run --rm populate --provider fixture
```

Then:

```sh
pnpm install --frozen-lockfile
pnpm exec playwright install --only-shell chromium
BASE_URL=http://localhost:8080 pnpm test
```

Tag each test with the user journey it follows, such as
`{ tag: "@create-and-follow-a-link" }`, so a failure says which journey broke.
