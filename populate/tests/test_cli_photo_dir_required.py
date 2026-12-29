"""The populate CLI refuses to run without a photo directory."""

import pytest

from dailydriver_populate import cli

# Nothing listens on port 1, so a run that wrongly goes on fails fast.
DB_URL = "postgres://u:p@127.0.0.1:1/db"
MESSAGE = "--photo-dir or PHOTO_DIR is required"


def test_photo_dir_required_with_database_flag(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    monkeypatch.delenv("DATABASE_URL", raising=False)
    with pytest.raises(SystemExit) as exc:
        cli.main(["--provider", "fixture", "--database-url", DB_URL])
    assert exc.value.code == 2
    assert MESSAGE in capsys.readouterr().err


def test_photo_dir_required_with_database_env(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    monkeypatch.setenv("DATABASE_URL", DB_URL)
    with pytest.raises(SystemExit) as exc:
        cli.main(["--provider", "fixture"])
    assert exc.value.code == 2
    assert MESSAGE in capsys.readouterr().err
