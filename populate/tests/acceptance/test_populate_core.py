"""Acceptance tests: validation, upsert, history safety, report, atomicity."""

from collections.abc import Callable, Iterator
from dataclasses import replace
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

import psycopg
import pytest

from dailydriver_populate.providers import CarRecord, PhotoFile

Rec = Callable[..., CarRecord]
Populate = Callable[..., Any]
Query = Callable[..., list[tuple[Any, ...]]]

CARS_ALL = "SELECT * FROM cars ORDER BY id"


def test_ac1_blank_summary_skipped(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query, acc_files: Any
) -> None:
    res = acc_populate(
        [
            acc_rec("A", "One", summary=""),
            acc_rec("A", "Two", summary="   "),
        ]
    )
    assert acc_query("SELECT count(*) FROM cars") == [(0,)]
    assert acc_files() == []
    assert "populate: skipped A One: missing summary" in res.out
    assert "populate: skipped A Two: missing summary" in res.out


def test_ac2_no_year_skipped(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query, acc_files: Any
) -> None:
    res = acc_populate([acc_rec("Buick", "Riviera", year_introduced=None)])
    assert acc_query("SELECT count(*) FROM cars") == [(0,)]
    assert acc_files() == []
    assert "populate: skipped Buick Riviera: missing year introduced" in res.out


def test_ac3_no_photo_skipped(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query, acc_files: Any
) -> None:
    empty = PhotoFile(data=b"", ext="png", source_url=None, credit=None, license=None)
    res = acc_populate(
        [acc_rec("A", "One", photo=None), acc_rec("A", "Two", photo=empty)]
    )
    assert acc_query("SELECT count(*) FROM cars") == [(0,)]
    assert acc_files() == []
    assert "populate: skipped A One: missing photo" in res.out
    assert "populate: skipped A Two: missing photo" in res.out


def test_ac4_several_missing_fields_one_line(
    acc_rec: Rec, acc_populate: Populate
) -> None:
    res = acc_populate(
        [acc_rec("A", "One", summary="", year_introduced=None, photo=None)]
    )
    lines = [ln for ln in res.out if ln.startswith("populate: skipped ")]
    assert lines == ["populate: skipped A One: missing photo, year introduced, summary"]
    assert res.out[-1] == "populate: new=0 changed=0 unchanged=0 skipped=1"


def test_ac5_skipped_leaves_existing_row(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    acc_populate([acc_rec("Chevrolet", "Corvette", summary="S1")])
    before = acc_query(CARS_ALL)
    res = acc_populate([acc_rec("Chevrolet", "Corvette", summary="")])
    assert acc_query(CARS_ALL) == before
    assert acc_query("SELECT summary FROM cars") == [("S1",)]
    assert "populate: skipped Chevrolet Corvette: missing summary" in res.out


def test_ac6_new_car_inserted(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query, acc_photo_dir: Path
) -> None:
    rec = acc_rec("Pontiac", "GTO", new_price_usd=1234, in_production=True)
    res = acc_populate([rec])
    assert res.code == 0
    rows = acc_query(
        "SELECT slug, summary, year_introduced, kind, in_production,"
        " new_price_usd, price_as_of, price_source_url, photo_key,"
        " photo_source_url, photo_credit, photo_license, fact_sources"
        " FROM cars WHERE brand = 'Pontiac' AND name = 'GTO'"
    )
    assert len(rows) == 1
    (
        slug,
        summary,
        year,
        kind,
        prod,
        price,
        as_of,
        src,
        key,
        psrc,
        cred,
        lic,
        facts,
    ) = rows[0]
    assert slug == rec.slug
    assert summary == rec.summary
    assert year == rec.year_introduced
    assert kind == rec.kind
    assert prod is True
    assert price == 1234
    assert as_of == rec.price_as_of
    assert src == rec.price_source_url
    assert psrc == rec.photo.source_url  # type: ignore[union-attr]
    assert cred == "Someone"
    assert lic == "CC0"
    assert facts == rec.fact_sources
    assert (acc_photo_dir / key).read_bytes() == rec.photo.data  # type: ignore[union-attr]
    assert acc_query("SELECT count(*) FROM cars") == [(1,)]
    assert "populate: new Pontiac GTO" in res.out


def test_ac7_existing_car_updated_keeping_id(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    acc_populate([acc_rec("Pontiac", "GTO", summary="S1")])
    [(n,)] = acc_query("SELECT id FROM cars")
    res = acc_populate([acc_rec("Pontiac", "GTO", summary="S2")])
    assert acc_query("SELECT id, brand, name, summary FROM cars") == [
        (n, "Pontiac", "GTO", "S2")
    ]
    assert "populate: changed Pontiac GTO" in res.out


def test_ac8_identical_record_unchanged(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    cars = [acc_rec("A", "One"), acc_rec("B", "Two"), acc_rec("C", "Three")]
    acc_populate(cars)
    before = acc_query(CARS_ALL)
    res = acc_populate(cars)
    assert acc_query(CARS_ALL) == before
    assert res.out[-1] == "populate: new=0 changed=0 unchanged=3 skipped=0"


def test_ac9_same_model_two_brands(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    res = acc_populate([acc_rec("Chevrolet", "Blazer"), acc_rec("GMC", "Blazer")])
    assert acc_query("SELECT count(*) FROM cars") == [(2,)]
    assert "populate: new Chevrolet Blazer" in res.out
    assert "populate: new GMC Blazer" in res.out
    assert res.out[-1] == "populate: new=2 changed=0 unchanged=0 skipped=0"


def _seed_three(acc_rec: Rec, acc_populate: Populate) -> list[CarRecord]:
    cars = [acc_rec("A", "One"), acc_rec("B", "Two"), acc_rec("C", "Three")]
    acc_populate(cars)
    return cars


def test_ac10_history_untouched(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query, acc_db_url: str
) -> None:
    cars = _seed_three(acc_rec, acc_populate)
    t1 = datetime(2025, 3, 1, 12, 0, tzinfo=UTC)
    t2 = datetime(2025, 3, 2, 8, 30, tzinfo=UTC)
    ids = [r[0] for r in acc_query("SELECT id FROM cars ORDER BY id")]
    with psycopg.connect(acc_db_url) as conn:
        conn.execute(
            "INSERT INTO learned_cars (car_id, learned_at, is_extra)"
            " VALUES (%s, %s, true)",
            (ids[0], t1),
        )
        conn.execute(
            "UPDATE today_state SET car_id = %s, offered_at = %s WHERE id = 1",
            (ids[1], t2),
        )
        conn.commit()
    learned = acc_query("SELECT * FROM learned_cars ORDER BY car_id")
    today = acc_query("SELECT * FROM today_state ORDER BY id")
    assert learned == [(ids[0], t1, True)]
    res = acc_populate(
        [
            replace(cars[0], summary="changed one"),
            replace(cars[1], summary="changed two"),
            acc_rec("D", "Four"),
        ]
    )
    assert res.code == 0
    assert acc_query("SELECT * FROM learned_cars ORDER BY car_id") == learned
    assert acc_query("SELECT * FROM today_state ORDER BY id") == today


def test_ac11_absent_car_kept(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    cars = _seed_three(acc_rec, acc_populate)
    before = acc_query(CARS_ALL)
    acc_populate(cars[:2])
    assert acc_query("SELECT count(*) FROM cars") == [(3,)]
    assert acc_query(CARS_ALL)[2] == before[2]


class AccRecordingConn:
    def __init__(self, conn: Any, log: list[str]) -> None:
        self._conn = conn
        self._log = log

    def __enter__(self) -> AccRecordingConn:
        self._conn.__enter__()
        return self

    def __exit__(self, *exc: Any) -> Any:
        return self._conn.__exit__(*exc)

    def execute(self, sql: Any, *args: Any, **kw: Any) -> Any:
        self._log.append(sql if isinstance(sql, str) else str(sql))
        return self._conn.execute(sql, *args, **kw)

    def __getattr__(self, name: str) -> Any:
        return getattr(self._conn, name)


def test_ac12_only_cars_written(
    acc_rec: Rec,
    acc_populate: Populate,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    acc_populate([acc_rec("A", "One")])
    log: list[str] = []
    real = psycopg.connect

    def recording(*a: Any, **kw: Any) -> AccRecordingConn:
        return AccRecordingConn(real(*a, **kw), log)

    monkeypatch.setattr(psycopg, "connect", recording)
    res = acc_populate([acc_rec("A", "One", summary="new text"), acc_rec("B", "Two")])
    assert res.code == 0
    assert res.out[-1] == "populate: new=1 changed=1 unchanged=0 skipped=0"
    writes = [
        s
        for s in log
        if s.lstrip().split(None, 1)[0].upper()
        not in ("SELECT", "BEGIN", "COMMIT", "ROLLBACK", "SHOW", "SET")
    ]
    kinds = {s.lstrip().split(None, 1)[0].upper() for s in writes}
    assert kinds == {"INSERT", "UPDATE"}
    for s in writes:
        words = s.lower().split()
        assert "cars" in words
        assert "learned_cars" not in words
        assert "today_state" not in words
    assert not any("delete" in s.lower() or "truncate" in s.lower() for s in log)


def test_ac15_per_car_lines(acc_rec: Rec, acc_populate: Populate) -> None:
    acc_populate([acc_rec("Chevrolet", "Corvette"), acc_rec("Ford", "Fairlane")])
    res = acc_populate(
        [
            acc_rec("Pontiac", "GTO"),
            acc_rec("Chevrolet", "Corvette", summary="different"),
            acc_rec("Ford", "Fairlane"),
            acc_rec("Buick", "Riviera", year_introduced=None),
        ]
    )
    assert "populate: new Pontiac GTO" in res.out
    assert "populate: changed Chevrolet Corvette" in res.out
    assert "populate: skipped Buick Riviera: missing year introduced" in res.out
    assert not [ln for ln in res.out if "Fairlane" in ln]
    assert len(res.out) == 4


def test_ac16_totals_line_last(acc_rec: Rec, acc_populate: Populate) -> None:
    acc_populate([acc_rec("Chevrolet", "Corvette"), acc_rec("Ford", "Fairlane")])
    res = acc_populate(
        [
            acc_rec("Pontiac", "GTO"),
            acc_rec("Chevrolet", "Corvette", summary="different"),
            acc_rec("Ford", "Fairlane"),
            acc_rec("Buick", "Riviera", year_introduced=None),
        ]
    )
    assert res.code == 0
    assert res.out[-1] == "populate: new=1 changed=1 unchanged=1 skipped=1"


def test_ac17_all_skipped_still_reports(acc_rec: Rec, acc_populate: Populate) -> None:
    res = acc_populate(
        [acc_rec("A", "One", summary=""), acc_rec("B", "Two", summary="")]
    )
    assert res.code == 0
    assert res.out[:2] == [
        "populate: skipped A One: missing summary",
        "populate: skipped B Two: missing summary",
    ]
    assert res.out[-1] == "populate: new=0 changed=0 unchanged=0 skipped=2"
    assert len(res.out) == 3


def test_ac18_failure_rolls_back(
    acc_rec: Rec, acc_populate: Populate, acc_query: Query
) -> None:
    cars = [acc_rec("A", "One"), acc_rec("B", "Two")]
    acc_populate(cars)
    before = acc_query(CARS_ALL)

    def provider() -> Iterator[CarRecord]:
        yield replace(cars[0], summary="changed before failure")
        raise RuntimeError("boom")
        yield acc_rec("N", "New")  # pragma: no cover

    res = acc_populate(provider())
    assert res.code == 1
    assert res.out == []
    assert res.err.splitlines()[0].startswith("populate: error")
    assert acc_query(CARS_ALL) == before
