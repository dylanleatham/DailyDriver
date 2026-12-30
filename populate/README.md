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

### Photo store

Photos go to exactly one store: a directory (`--photo-dir` / `PHOTO_DIR`) or a
Cloud Storage bucket (`--photo-bucket` / `PHOTO_BUCKET`, using Application
Default Credentials). Setting both, or neither, is a usage error (exit 2).

Each photo is stored under its content hash: `<64 lowercase hex sha256>.<ext>`
where `ext` is `jpg`, `png` or `webp`, decided from the file's leading bytes.
The photo is stored before the car row; a storage error fails the run.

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
