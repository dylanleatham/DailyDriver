"""The populate CLI without --provider exits 2 and says it is required."""

from pathlib import Path

import pytest

from dailydriver_populate import cli


def _run(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> tuple[int, Path]:
    photos = tmp_path / "photos"
    monkeypatch.setenv("DATABASE_URL", "postgresql://u:p@127.0.0.1:1/none")
    monkeypatch.setenv("PHOTO_DIR", str(photos))
    try:
        code = cli.main([])
    except SystemExit as exc:  # argparse exits instead of returning
        code = exc.code if isinstance(exc.code, int) else 1
    return code, photos


def test_exits_two(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    code, _ = _run(monkeypatch, tmp_path)
    assert code == 2


def test_stderr_says_provider_required(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _run(monkeypatch, tmp_path)
    out, err = capsys.readouterr()
    assert "--provider" in err
    assert "required" in err
    assert "populate:" not in out


def test_populates_nothing(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _, photos = _run(monkeypatch, tmp_path)
    assert not photos.exists() or not any(photos.iterdir())
