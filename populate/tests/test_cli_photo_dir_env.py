from pathlib import Path
from typing import Any

import pytest

from dailydriver_populate import catalog as pd_catalog
from dailydriver_populate import cli as pd_cli


class FakeCatalog:
    def __init__(self, conninfo: str) -> None:
        self.conninfo = conninfo

    def __enter__(self) -> "FakeCatalog":
        return self

    def __exit__(self, *exc: Any) -> None:
        return None

    def upsert(self, record: Any, photo_key: str) -> str:
        return "new"


@pytest.fixture(autouse=True)
def fake_db(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(pd_catalog, "PostgresCatalog", FakeCatalog, raising=False)
    monkeypatch.setattr(pd_cli, "PostgresCatalog", FakeCatalog, raising=False)
    monkeypatch.setenv("DATABASE_URL", "postgres://unused/unused")


def _files(d: Path) -> list[Path]:
    return [p for p in d.rglob("*") if p.is_file()]


def test_photo_dir_required_without_env(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    with pytest.raises(SystemExit) as exc:
        pd_cli.main(["--provider", "fixture"])
    assert exc.value.code == 2
    assert "photo-dir" in capsys.readouterr().err


def test_env_photo_dir_used(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    target = tmp_path / "envphotos"
    monkeypatch.setenv("PHOTO_DIR", str(target))
    assert pd_cli.main(["--provider", "fixture"]) == 0
    assert len(_files(target)) >= 3


def test_flag_overrides_env(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    env_dir = tmp_path / "envphotos"
    flag_dir = tmp_path / "flagphotos"
    monkeypatch.setenv("PHOTO_DIR", str(env_dir))
    assert pd_cli.main(["--provider", "fixture", "--photo-dir", str(flag_dir)]) == 0
    assert len(_files(flag_dir)) >= 3
    assert not env_dir.exists() or _files(env_dir) == []
