import hashlib
import os
import uuid
from collections.abc import Iterator, Sequence
from dataclasses import replace
from pathlib import Path
from typing import Any

import psycopg
import pytest

from dailydriver_populate import cli
from dailydriver_populate.catalog import Outcome, PostgresCatalog
from dailydriver_populate.photos import DirPhotoWriter, photo_key
from dailydriver_populate.providers import CarRecord, get_provider
from dailydriver_populate.providers.fixture import FixtureProvider

MIGRATIONS = Path(__file__).resolve().parents[2] / "internal" / "db" / "migrations"


def test_fixture_provider() -> None:
    provider = get_provider("fixture")
    assert provider.name == "fixture"
    cars = list(provider.cars())
    assert len(cars) >= 3
    assert len({c.slug for c in cars}) == len(cars)
    for c in cars:
        assert c.slug and c.brand and c.name and c.summary and c.kind
        assert c.year_introduced
        assert c.photo is not None
        assert c.photo.data.startswith(b"\x89PNG")
        assert "test" in c.name.lower() + c.brand.lower()
        assert c.new_price_usd is None


def test_unknown_provider() -> None:
    with pytest.raises(ValueError):
        get_provider("nope")


def test_photo_key() -> None:
    rec = next(iter(FixtureProvider().cars()))
    assert rec.photo is not None
    digest = hashlib.sha256(rec.photo.data).hexdigest()[:12]
    assert photo_key(rec) == f"{rec.slug}-{digest}.png"


def test_dir_photo_writer(tmp_path: Path) -> None:
    w = DirPhotoWriter(tmp_path / "a" / "b")
    w.put("x.png", b"one")
    w.put("x.png", b"two")
    assert (tmp_path / "a" / "b" / "x.png").read_bytes() == b"two"
    assert [p.name for p in (tmp_path / "a" / "b").iterdir()] == ["x.png"]


def test_dir_photo_writer_cleans_up_on_error(tmp_path: Path) -> None:
    w = DirPhotoWriter(tmp_path)
    (tmp_path / "x.png").mkdir()  # os.replace of a file onto a directory fails
    with pytest.raises(OSError):
        w.put("x.png", b"data")
    assert [p.name for p in tmp_path.iterdir()] == ["x.png"]


class MemCatalog:
    def __init__(self) -> None:
        self.rows: dict[tuple[str, str], tuple[CarRecord, str]] = {}

    def upsert(self, record: CarRecord, photo_key: str) -> Outcome:
        old = self.rows.get((record.brand, record.name))
        self.rows[(record.brand, record.name)] = (record, photo_key)
        if old is None:
            return "new"
        return "unchanged" if old == (record, photo_key) else "changed"


class ListProvider:
    name = "list"

    def __init__(self, cars: Sequence[CarRecord]) -> None:
        self._cars = cars

    def cars(self) -> Sequence[CarRecord]:
        return self._cars


def test_run_counts_and_skips(tmp_path: Path) -> None:
    cars = list(FixtureProvider().cars())
    photo = cars[0].photo
    assert photo is not None
    bad = [
        replace(cars[0], name="A", summary=""),
        replace(cars[0], name="B", year_introduced=None),
        replace(cars[0], name="C", photo=replace(photo, data=b"")),
    ]
    mem = MemCatalog()
    writer = DirPhotoWriter(tmp_path)
    report = cli.run(ListProvider(cars + bad), mem, writer)
    assert (report.new, report.changed, report.unchanged, report.skipped) == (
        len(cars),
        0,
        0,
        3,
    )
    assert len(list(tmp_path.iterdir())) == len(cars)
    again = cli.run(ListProvider(cars), mem, writer)
    assert (again.new, again.unchanged) == (0, len(cars))
    changed = cli.run(ListProvider([replace(cars[0], summary="Other")]), mem, writer)
    assert changed.changed == 1


def test_main_requires_options(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("DATABASE_URL", raising=False)
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    with pytest.raises(SystemExit) as e:
        cli.main(["--provider", "fixture", "--photo-dir", "x"])
    assert e.value.code == 2
    with pytest.raises(SystemExit) as e2:
        cli.main(["--provider", "fixture", "--database-url", "x"])
    assert e2.value.code == 2
    with pytest.raises(SystemExit) as e3:
        cli.main([])
    assert e3.value.code == 2


def test_main_reports_errors(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            "postgresql://127.0.0.1:1/none?connect_timeout=1",
            "--photo-dir",
            str(tmp_path),
        ]
    )
    assert code == 1
    assert "populate: error" in capsys.readouterr().err


class FakeResult:
    def __init__(self, row: tuple[Any, ...] | None) -> None:
        self.row = row

    def fetchone(self) -> tuple[Any, ...] | None:
        return self.row


class FakeConn:
    def __init__(self) -> None:
        # (brand, name) -> (id, slug, *columns, fact_sources)
        self.stored: dict[tuple[str, str], tuple[Any, ...]] = {}
        self.log: list[str] = []

    def execute(self, sql: str, params: Any = None) -> FakeResult:
        if sql.startswith("SELECT"):
            return FakeResult(self.stored.get((params[0], params[1])))
        if sql.startswith("INSERT"):
            # params: slug, brand, name, ..., facts
            row = (len(self.stored) + 1, params[0], *params[1:-1])
            self.stored[(params[1], params[2])] = (*row, json_loads(params[-1]))
        else:
            # params: slug, brand, name, ..., facts, id
            old = next(r for r in self.stored.values() if r[0] == params[-1])
            del self.stored[(old[2], old[3])]
            self.stored[(params[1], params[2])] = (
                params[-1],
                *params[:-2],
                json_loads(params[-2]),
            )
        return FakeResult(None)

    def commit(self) -> None:
        self.log.append("commit")

    def rollback(self) -> None:
        self.log.append("rollback")

    def close(self) -> None:
        self.log.append("close")


def json_loads(s: str) -> Any:
    import json

    return json.loads(s)


def test_postgres_catalog_with_fake_connection(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    conn = FakeConn()
    monkeypatch.setattr(psycopg, "connect", lambda _c: conn)
    rec = next(iter(FixtureProvider().cars()))
    with PostgresCatalog("x") as cat:
        assert cat.upsert(rec, "k.png") == "new"
        assert cat.upsert(rec, "k.png") == "unchanged"
        assert cat.upsert(replace(rec, summary="Z"), "k.png") == "changed"
        assert cat.upsert(replace(rec, summary="Z"), "k.png") == "unchanged"
        assert cat.upsert(replace(rec, name="Z"), "k.png") == "new"
    assert {r[0] for r in conn.stored.values()} == {1, 2}
    assert conn.log == ["commit", "close"]
    with pytest.raises(RuntimeError), PostgresCatalog("x"):
        raise RuntimeError("boom")
    assert conn.log[-2:] == ["rollback", "close"]


@pytest.fixture
def db_url() -> Iterator[str]:
    base = os.environ.get("TEST_DATABASE_URL")
    if not base:
        pytest.skip("TEST_DATABASE_URL is not set")
    files = sorted(MIGRATIONS.glob("*.sql"))
    if not files:
        pytest.skip("no migrations found")
    name = f"dd_test_{uuid.uuid4().hex[:16]}"
    with psycopg.connect(base, autocommit=True) as admin:
        admin.execute(f'CREATE DATABASE "{name}"')
    url = psycopg.conninfo.make_conninfo(base, dbname=name)
    try:
        with psycopg.connect(url, autocommit=True) as conn:
            for f in files:
                conn.execute(f.read_text(encoding="utf-8"))
        yield url
    finally:
        with psycopg.connect(base, autocommit=True) as admin:
            admin.execute(f'DROP DATABASE IF EXISTS "{name}" WITH (FORCE)')


def test_cli_against_postgres(db_url: str, tmp_path: Path) -> None:
    args = [
        "--provider",
        "fixture",
        "--database-url",
        db_url,
        "--photo-dir",
        str(tmp_path),
    ]
    assert cli.main(args) == 0
    with psycopg.connect(db_url) as conn:
        n = conn.execute("SELECT count(*) FROM cars").fetchone()
        assert n is not None and n[0] >= 3
        conn.execute(
            "INSERT INTO learned_cars (car_id, learned_at) "
            "SELECT id, now() FROM cars LIMIT 1"
        )
        conn.commit()
        conn.execute(
            "UPDATE cars SET summary = 'Edited' WHERE slug = 'fixture-coupe-a'"
        )
        conn.commit()
    assert cli.main(args) == 0
    with psycopg.connect(db_url) as conn:
        row = conn.execute(
            "SELECT name FROM cars WHERE slug = 'fixture-coupe-a'"
        ).fetchone()
        assert row == ("Fixture Coupe A",)
        summary = conn.execute(
            "SELECT summary FROM cars WHERE slug = 'fixture-coupe-a'"
        ).fetchone()
        assert summary is not None and summary[0] != "Edited"
        learned = conn.execute("SELECT count(*) FROM learned_cars").fetchone()
        assert learned == (1,)
    assert len(list(tmp_path.iterdir())) >= 3


def test_missing_fields() -> None:
    from dailydriver_populate.validate import missing_fields

    rec: CarRecord = next(iter(FixtureProvider().cars()))
    assert rec.photo is not None
    assert missing_fields(rec) == []
    bare = replace(rec, photo=None, year_introduced=None, summary="  \n")
    assert missing_fields(bare) == ["photo", "year introduced", "summary"]
    empty = replace(rec, photo=replace(rec.photo, data=b""))
    assert missing_fields(empty) == ["photo"]


def test_report_totals() -> None:
    r = cli.Report(new=1, changed=2, unchanged=3, skipped=4)
    assert r.totals() == "populate: new=1 changed=2 unchanged=3 skipped=4"


def test_run_lines(tmp_path: Path) -> None:
    cars = list(FixtureProvider().cars())
    skipped = replace(cars[0], name="Nope", summary="")
    mem = MemCatalog()
    writer = DirPhotoWriter(tmp_path)
    first = cli.run(ListProvider([cars[0], skipped]), mem, writer)
    assert first.lines == [
        f"populate: new {cars[0].brand} {cars[0].name}",
        f"populate: skipped {cars[0].brand} Nope: missing summary",
    ]
    again = cli.run(ListProvider([replace(cars[0], summary="x")]), mem, writer)
    assert again.lines == [f"populate: changed {cars[0].brand} {cars[0].name}"]
    same = cli.run(ListProvider([replace(cars[0], summary="x")]), mem, writer)
    assert same.lines == []
