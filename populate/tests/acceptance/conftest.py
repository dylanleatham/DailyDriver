"""Shared fixtures for the populate acceptance tests."""

import os
import uuid
from collections.abc import Callable, Iterator
from dataclasses import dataclass
from datetime import date
from pathlib import Path
from typing import Any

import psycopg
import psycopg.conninfo
import pytest

from dailydriver_populate import cli
from dailydriver_populate.providers import CarRecord, PhotoFile

ACC_MIGRATIONS = (
    Path(__file__).resolve().parents[3] / "internal" / "db" / "migrations"
)


class AccListProvider:
    name = "list"

    def __init__(self, cars: Any) -> None:
        self._cars = cars

    def cars(self) -> Any:
        return self._cars


@dataclass
class AccResult:
    code: int
    out: list[str]
    err: str


@pytest.fixture
def acc_db_url() -> Iterator[str]:
    base = os.environ.get("TEST_DATABASE_URL")
    if not base:
        pytest.skip("TEST_DATABASE_URL is not set")
    files = sorted(ACC_MIGRATIONS.glob("*.sql"))
    if not files:
        pytest.skip("no migrations found")
    name = f"dd_acc_{uuid.uuid4().hex[:16]}"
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


@pytest.fixture
def acc_photo_dir(tmp_path: Path) -> Path:
    return tmp_path / "photos"


@pytest.fixture
def acc_files(acc_photo_dir: Path) -> Callable[[], list[str]]:
    def files() -> list[str]:
        if not acc_photo_dir.exists():
            return []
        return sorted(p.name for p in acc_photo_dir.iterdir())

    return files


@pytest.fixture
def acc_rec() -> Callable[..., CarRecord]:
    def make(brand: str, name: str, **kw: Any) -> CarRecord:
        photo = kw.pop("photo", "default")
        if photo == "default":
            photo = PhotoFile(
                data=b"\x89PNG-" + f"{brand}/{name}".encode(),
                ext="png",
                source_url="https://example.test/p.png",
                credit="Someone",
                license="CC0",
            )
        fields: dict[str, Any] = {
            "slug": f"{brand}-{name}".lower().replace(" ", "-"),
            "brand": brand,
            "name": name,
            "summary": f"Summary of {brand} {name}",
            "year_introduced": 1970,
            "kind": "coupe",
            "in_production": False,
            "new_price_usd": None,
            "price_as_of": date(2024, 1, 2),
            "price_source_url": None,
            "fact_sources": ["https://example.test/facts"],
            "photo": photo,
        }
        fields.update(kw)
        return CarRecord(**fields)

    return make


@pytest.fixture
def acc_populate(
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    acc_db_url: str,
    acc_photo_dir: Path,
) -> Callable[..., AccResult]:
    def go(cars: Any, extra: list[str] | None = None) -> AccResult:
        monkeypatch.setattr(cli, "get_provider", lambda _n: AccListProvider(cars))
        capsys.readouterr()
        code = cli.main(
            [
                "--provider",
                "fixture",
                "--database-url",
                acc_db_url,
                "--photo-dir",
                str(acc_photo_dir),
                *(extra or []),
            ]
        )
        cap = capsys.readouterr()
        return AccResult(code, cap.out.splitlines(), cap.err)

    return go


@pytest.fixture
def acc_query(acc_db_url: str) -> Callable[..., list[tuple[Any, ...]]]:
    def q(sql: str, params: Any = None) -> list[tuple[Any, ...]]:
        with psycopg.connect(acc_db_url) as conn:
            return conn.execute(sql, params).fetchall()

    return q
