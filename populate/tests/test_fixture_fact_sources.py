import importlib
from pathlib import Path
from typing import Any

from dailydriver_populate.providers import get_provider


def _fact_sources_find(name: str) -> Any:
    for mod in ("catalog", "photos", "cli", "populate"):
        try:
            m = importlib.import_module(f"dailydriver_populate.{mod}")
        except ImportError:
            continue
        if hasattr(m, name):
            return getattr(m, name)
    raise AssertionError(f"{name} not found")


class _FactSourcesCatalog:
    def __init__(self) -> None:
        self.slugs: list[str] = []
        self.fact_sources: list[object] = []

    def upsert(self, record: Any, photo_key: str) -> str:
        self.slugs.append(record.slug)
        self.fact_sources.append(record.fact_sources)
        return "new"


def test_fixture_fact_sources_empty_list() -> None:
    cars = list(get_provider("fixture").cars())
    assert len(cars) >= 3
    for car in cars:
        assert car.fact_sources is not None
        assert isinstance(car.fact_sources, list)
        assert car.fact_sources == []
        assert list(iter(car.fact_sources)) == []


def test_fixture_fact_sources_run_writes_all(tmp_path: Path) -> None:
    run = _fact_sources_find("run")
    writer_cls = _fact_sources_find("DirPhotoWriter")
    expected = [c.slug for c in get_provider("fixture").cars()]
    catalog = _FactSourcesCatalog()
    report = run(get_provider("fixture"), catalog, writer_cls(tmp_path / "photos"))
    assert catalog.slugs == expected
    assert all(fs == [] for fs in catalog.fact_sources)
    assert report.new == len(expected)
    assert report.skipped == 0
    assert len(list((tmp_path / "photos").iterdir())) == len(expected)
