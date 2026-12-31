# dailydriver-populate

The Daily Driver catalog populate CLI. It writes car records to Postgres and
car photos to the photo directory.

## Run it

With the Compose stack from the repo root:

```sh
docker compose up
docker compose run --rm populate --provider fixture
```

To start over, run `docker compose down -v`.

Without Docker:

```sh
uv run python -m dailydriver_populate --provider fixture \
  --database-url postgres://... --photo-dir ./photos
```

`--database-url` and `--photo-dir` default to `DATABASE_URL` and `PHOTO_DIR`.
[uv](https://docs.astral.sh/uv/) installs the Python version in
`.python-version` and the packages `uv.lock` pins.

## What a run reports

A car's identity is its brand and name (exact, case-sensitive). A run updates
the matching row and keeps its id, or adds a new one. A record with no photo,
no year introduced or no summary is skipped. The run prints one line per car
that is new, changed or skipped, then a totals line:

```
populate: new Brand Name
populate: changed Brand Name
populate: skipped Brand Name: missing photo, year introduced
populate: new=1 changed=1 unchanged=0 skipped=1
```

Unchanged cars get no line. The lines print only after the run commits. On
failure nothing is written to the cars table, stdout is empty and the exit
code is 1.

## Develop

```sh
uv run ruff check
uv run ruff format --check
uv run mypy .
uv run pytest --cov=.
```

GitHub Actions runs the same checks and builds the container image on every
pull request (`.github/workflows/ci.yml`).

## Layout

- `dailydriver_populate/cli.py`: the entry point.
- `dailydriver_populate/providers/`: the Provider protocol and the fixture
  provider.
- `tests/`: the tests, run with pytest.
