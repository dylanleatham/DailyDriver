from pathlib import Path
from types import TracebackType
from typing import Any

import pytest

from dailydriver_populate import catalog, cli
from dailydriver_populate.providers.fixture import FixtureProvider

_STORE: dict[tuple[str, str], tuple[Any, str]] = {}


class _SummaryFakeCatalog:
    """In-memory stand-in for PostgresCatalog, sharing state across runs."""

    def __init__(self, conninfo: str) -> None:
        self.conninfo = conninfo

    def __enter__(self) -> _SummaryFakeCatalog:
        return self

    def __exit__(
        self,
        exc_type: type[BaseException] | None,
        exc: BaseException | None,
        tb: TracebackType | None,
    ) -> None:
        return None

    def close(self) -> None:
        return None

    def commit(self) -> None:
        return None

    def upsert(self, record: Any, photo_key: str) -> str:
        old = _STORE.get((record.brand, record.name))
        _STORE[(record.brand, record.name)] = (record, photo_key)
        if old is None:
            return "new"
        if old != (record, photo_key):
            return "changed"
        return "unchanged"


def _summary_run(capsys: pytest.CaptureFixture[str], tmp_path: Path) -> tuple[int, str]:
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            "postgres://fake/fake",
            "--photo-dir",
            str(tmp_path / "photos"),
        ]
    )
    return code, capsys.readouterr().out


def test_summary_lines_on_two_runs(
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    tmp_path: Path,
) -> None:
    _STORE.clear()
    monkeypatch.setattr(catalog, "PostgresCatalog", _SummaryFakeCatalog)
    monkeypatch.setattr(cli, "PostgresCatalog", _SummaryFakeCatalog, raising=False)
    n = len(list(FixtureProvider().cars()))
    assert n >= 3

    code, out = _summary_run(capsys, tmp_path)
    assert code == 0
    assert f"populate: new={n} changed=0 unchanged=0 skipped=0" in out.splitlines()

    code, out = _summary_run(capsys, tmp_path)
    assert code == 0
    assert f"populate: new=0 changed=0 unchanged={n} skipped=0" in out.splitlines()
