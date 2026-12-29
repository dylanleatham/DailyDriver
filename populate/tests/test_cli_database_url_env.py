"""The populate CLI takes the database url from DATABASE_URL unless overridden."""

from pathlib import Path
from typing import Any

import pytest

from dailydriver_populate import catalog as cat_mod
from dailydriver_populate import cli


class CliEnvFakeCatalog:
    """Records the conninfo it is built with and accepts every record."""

    conninfos: list[str] = []

    def __init__(self, conninfo: str, *args: Any, **kwargs: Any) -> None:
        CliEnvFakeCatalog.conninfos.append(conninfo)

    def __enter__(self) -> "CliEnvFakeCatalog":
        return self

    def __exit__(self, *exc: object) -> None:
        return None

    def upsert(self, record: Any, photo_key: str) -> str:
        return "new"

    def close(self) -> None:
        return None

    def commit(self) -> None:
        return None


@pytest.fixture
def cli_env_fake(monkeypatch: pytest.MonkeyPatch) -> type[CliEnvFakeCatalog]:
    CliEnvFakeCatalog.conninfos = []
    monkeypatch.setattr(cat_mod, "PostgresCatalog", CliEnvFakeCatalog)
    if hasattr(cli, "PostgresCatalog"):
        monkeypatch.setattr(cli, "PostgresCatalog", CliEnvFakeCatalog)
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    monkeypatch.delenv("DATABASE_URL", raising=False)
    return CliEnvFakeCatalog


def test_env_database_url_is_used(
    cli_env_fake: type[CliEnvFakeCatalog],
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.setenv("DATABASE_URL", "postgresql://env-host/envdb")
    code = cli.main(["--provider", "fixture", "--photo-dir", str(tmp_path)])
    err = capsys.readouterr().err
    assert "database-url is required" not in err
    assert code == 0
    assert cli_env_fake.conninfos == ["postgresql://env-host/envdb"]


def test_explicit_overrides(
    cli_env_fake: type[CliEnvFakeCatalog],
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
) -> None:
    monkeypatch.setenv("DATABASE_URL", "postgresql://env-host/envdb")
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--photo-dir",
            str(tmp_path),
            "--database-url",
            "postgresql://flag-host/flagdb",
        ]
    )
    assert code == 0
    assert cli_env_fake.conninfos == ["postgresql://flag-host/flagdb"]


def test_missing_everywhere_exits_two(
    cli_env_fake: type[CliEnvFakeCatalog],
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    with pytest.raises(SystemExit) as exc:
        cli.main(["--provider", "fixture", "--photo-dir", str(tmp_path)])
    assert exc.value.code == 2
    assert "database-url" in capsys.readouterr().err
    assert cli_env_fake.conninfos == []
