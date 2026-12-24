# End-to-end tests

These tests drive the running app the way a user does, in a browser and over
HTTP. They go in `tests/`, one file per part of the app, and there are none
yet.

Start the app, then:

```sh
pnpm install --frozen-lockfile
pnpm exec playwright install --only-shell chromium
BASE_URL=http://localhost:8080 pnpm test
```

Tag each test with the user journey it follows, such as
`{ tag: "@create-and-follow-a-link" }`, so a failure says which journey broke.
