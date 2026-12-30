"""Acceptance tests for the populate CLI with the FixtureProvider.

Covers AC-2, AC-3 and AC-19.
"""

import os
import secrets
import socket
import sys
from pathlib import Path

import pytest

REPO = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / "populate"))

from dailydriver_populate import cli  # noqa: E402
from dailydriver_populate.catalog import Outcome  # noqa: E402
from dailydriver_populate.photos import DirPhotoWriter  # noqa: E402
from dailydriver_populate.providers import CarRecord, get_provider  # noqa: E402

MIGRATIONS = REPO / "internal" / "db" / "migrations"


class MemoryCatalog:
    """An in-memory Catalog: it records every upsert and opens no connection."""

    def __init__(self) -> None:
        self.rows: dict[str, tuple[CarRecord, str]] = {}

    def upsert(self, record: CarRecord, photo_key: str) -> Outcome:
        if record.slug not in self.rows:
            self.rows[record.slug] = (record, photo_key)
            return "new"
        if self.rows[record.slug] == (record, photo_key):
            return "unchanged"
        self.rows[record.slug] = (record, photo_key)
        return "changed"


def _block_network(monkeypatch: pytest.MonkeyPatch) -> list[object]:
    attempts: list[object] = []

    def refuse(self: socket.socket, address: object, *a: object, **k: object) -> None:
        attempts.append(address)
        raise AssertionError(f"network connection attempted: {address!r}")

    monkeypatch.setattr(socket.socket, "connect", refuse)
    monkeypatch.setattr(socket.socket, "connect_ex", refuse)
    return attempts


def test_fixture_provider_run_writes_cars_and_photos_without_network(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    attempts = _block_network(monkeypatch)
    provider = get_provider("fixture")
    assert provider.name == "fixture"
    catalog = MemoryCatalog()
    photo_dir = tmp_path / "photos"

    report = cli.run(provider, catalog, DirPhotoWriter(photo_dir))

    assert attempts == []
    assert report.new == len(catalog.rows) >= 2
    assert report.skipped == 0
    for record, key in catalog.rows.values():
        assert record.name and record.brand and record.summary
        assert record.year_introduced
        photo = photo_dir / key
        assert photo.is_file() and photo.stat().st_size > 0


def test_fixture_provider_is_selected_through_the_provider_interface() -> None:
    provider = get_provider("fixture")
    records = list(provider.cars())
    assert len(records) >= 2
    assert all(r.photo and r.photo.data for r in records)
    with pytest.raises(ValueError):
        get_provider("no-such-provider")


def test_cli_rejects_missing_provider_option() -> None:
    with pytest.raises(SystemExit) as exc:
        cli.main([])
    assert exc.value.code == 2


def test_cli_main_populates_database_and_photo_dir(tmp_path: Path) -> None:
    psycopg = pytest.importorskip("psycopg")
    from psycopg import sql

    admin_url = os.environ.get("TEST_DATABASE_URL")
    if not admin_url:
        pytest.skip("TEST_DATABASE_URL is not set")
    name = f"dd_test_{secrets.token_hex(8)}"
    with psycopg.connect(admin_url, autocommit=True) as admin:
        admin.execute(sql.SQL("CREATE DATABASE {}").format(sql.Identifier(name)))
    try:
        info = psycopg.conninfo.conninfo_to_dict(admin_url)
        info["dbname"] = name
        url = psycopg.conninfo.make_conninfo(**info)
        with psycopg.connect(url, autocommit=True) as conn:
            for f in sorted(MIGRATIONS.glob("*.sql")):
                conn.execute(f.read_text())

        photo_dir = tmp_path / "photos"
        photo_dir.mkdir()
        code = cli.main(
            [
                "--provider",
                "fixture",
                "--database-url",
                url,
                "--photo-dir",
                str(photo_dir),
            ]
        )
        assert code == 0

        with psycopg.connect(url) as conn:
            rows = conn.execute(
                "SELECT name, brand, summary, year_introduced, photo_key FROM cars"
            ).fetchall()
            assert len(rows) >= 2
            for name_, brand, summary, year, key in rows:
                assert name_ and brand and summary and year and key
                f = photo_dir / key
                assert f.is_file() and f.stat().st_size > 0
            assert conn.execute("SELECT count(*) FROM learned_cars").fetchone() == (0,)
    finally:
        with psycopg.connect(admin_url, autocommit=True) as admin:
            admin.execute(
                sql.SQL("DROP DATABASE IF EXISTS {} WITH (FORCE)").format(
                    sql.Identifier(name)
                )
            )
