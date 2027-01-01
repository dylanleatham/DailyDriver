# End-to-end tests

These tests drive the running app the way a user does, in a browser and over
HTTP. They go in `tests/`, one file per part of the app.

Start a fresh stack and load the fixture catalog (the test learns a car, so
reset with `docker compose down -v` first):

```sh
docker compose up -d --wait
docker compose run --rm populate --provider fixture
```

The stack must be fresh: with an empty garage Today shows a waiting car, and
once every car is learned there is no "Got it" button to click. Wait for
`docker compose up --wait` to report healthy before populating.

Then:

```sh
pnpm install --frozen-lockfile
pnpm exec playwright install --only-shell chromium
BASE_URL=http://localhost:8080 pnpm test
```

Tag each test with the user journey it follows, such as
`{ tag: "@create-and-follow-a-link" }`, so a failure says which journey broke.

## Order of the tests

`playwright.config.ts` has two projects. `learn` runs `learn-todays-car`,
which learns the stack's one car. `garage` runs every other spec, such as
`browse-the-garage`, and depends on `learn`: the garage tests run after
learn-todays-car and are skipped if it fails.
