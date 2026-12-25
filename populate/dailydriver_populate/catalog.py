"""The car catalog: a protocol and its Postgres implementation.

Only the cars table is ever written; learned_cars and today_state are not
touched.
"""

import json
from types import TracebackType
from typing import Literal, Protocol

import psycopg

from dailydriver_populate.providers import CarRecord

Outcome = Literal["new", "changed", "unchanged"]


class Catalog(Protocol):
    def upsert(self, record: CarRecord, photo_key: str) -> Outcome: ...


_COLUMNS = (
    "brand",
    "name",
    "summary",
    "year_introduced",
    "kind",
    "in_production",
    "new_price_usd",
    "price_as_of",
    "price_source_url",
    "photo_key",
    "photo_source_url",
    "photo_credit",
    "photo_license",
)

_SELECT = f"SELECT {', '.join(_COLUMNS)}, fact_sources FROM cars WHERE slug = %s"  # noqa: S608
_INSERT = (
    f"INSERT INTO cars (slug, {', '.join(_COLUMNS)}, fact_sources) "  # noqa: S608
    f"VALUES (%s, {', '.join(['%s'] * len(_COLUMNS))}, %s::jsonb)"
)
_UPDATE = (
    f"UPDATE cars SET {', '.join(c + ' = %s' for c in _COLUMNS)}, "  # noqa: S608
    "fact_sources = %s::jsonb, updated_at = now() WHERE slug = %s"
)


def _values(record: CarRecord, photo_key: str) -> list[object]:
    p = record.photo
    return [
        record.brand,
        record.name,
        record.summary,
        record.year_introduced,
        record.kind,
        record.in_production,
        record.new_price_usd,
        record.price_as_of,
        record.price_source_url,
        photo_key,
        p.source_url,
        p.credit,
        p.license,
    ]


class PostgresCatalog:
    def __init__(self, conninfo: str) -> None:
        self._conn = psycopg.connect(conninfo)

    def __enter__(self) -> PostgresCatalog:
        return self

    def __exit__(
        self,
        exc_type: type[BaseException] | None,
        exc: BaseException | None,
        tb: TracebackType | None,
    ) -> None:
        if exc_type is None:
            self._conn.commit()
        else:
            self._conn.rollback()
        self._conn.close()

    def upsert(self, record: CarRecord, photo_key: str) -> Outcome:
        values = _values(record, photo_key)
        facts = json.dumps(record.fact_sources)
        row = self._conn.execute(_SELECT, (record.slug,)).fetchone()
        if row is None:
            self._conn.execute(_INSERT, [record.slug, *values, facts])
            return "new"
        if list(row[:-1]) == values and row[-1] == record.fact_sources:
            return "unchanged"
        self._conn.execute(_UPDATE, [*values, facts, record.slug])
        return "changed"
