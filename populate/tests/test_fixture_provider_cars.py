import json
from importlib import resources
from typing import Any

from dailydriver_populate.providers.fixture import FixtureProvider


def _file_cars() -> list[dict[str, Any]]:
    raw = (
        resources.files("dailydriver_populate") / "fixtures" / "cars.json"
    ).read_text(encoding="utf-8")
    data = json.loads(raw)
    if isinstance(data, dict):
        data = data.get("cars", next(v for v in data.values() if isinstance(v, list)))
    assert isinstance(data, list)
    return data


def _year(c: dict[str, Any]) -> int:
    value = c.get("year_introduced", c.get("year"))
    assert value is not None
    return int(value)


def test_provider_matches_file_exactly() -> None:
    file_cars = _file_cars()
    got = list(FixtureProvider().cars())
    assert len(got) == len(file_cars)
    assert [r.slug for r in got] == [c["slug"] for c in file_cars]
    assert [r.name for r in got] == [str(c["name"]) for c in file_cars]
    assert [r.year_introduced for r in got] == [_year(c) for c in file_cars]


def test_provider_contains_named_fixture_cars() -> None:
    got = {r.slug: r for r in FixtureProvider().cars()}
    a = got["fixture-coupe-a"]
    b = got["fixture-sedan-b"]
    assert (a.name, a.year_introduced) == ("Fixture Coupe A", 2001)
    assert (b.name, b.year_introduced) == ("Fixture Sedan B", 2005)
    order = [r.slug for r in FixtureProvider().cars()]
    assert order.index("fixture-coupe-a") < order.index("fixture-sedan-b")


def test_provider_is_repeatable() -> None:
    first = [(r.slug, r.name, r.year_introduced) for r in FixtureProvider().cars()]
    second = [(r.slug, r.name, r.year_introduced) for r in FixtureProvider().cars()]
    assert first == second
    assert len(first) == len({s for s, _, _ in first})
