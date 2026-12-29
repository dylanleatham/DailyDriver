import pytest

from dailydriver_populate import cli

MSG = "--database-url or DATABASE_URL is required"
BAD_URL = "postgresql://127.0.0.1:1/none"


def _run(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: object,
    argv_extra: list[str],
    env_url: str | None,
) -> int:
    monkeypatch.delenv("DATABASE_URL", raising=False)
    if env_url is not None:
        monkeypatch.setenv("DATABASE_URL", env_url)
    monkeypatch.setenv("PHOTO_DIR", str(tmp_path))
    try:
        return cli.main(["--provider", "fixture", *argv_extra])
    except SystemExit as exc:
        return exc.code if isinstance(exc.code, int) else 1


def test_missing_url_exits_two(
    monkeypatch: pytest.MonkeyPatch, tmp_path: object
) -> None:
    assert _run(monkeypatch, tmp_path, [], None) == 2


def test_missing_url_message_on_stderr(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: object,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _run(monkeypatch, tmp_path, [], None)
    out = capsys.readouterr()
    assert MSG in out.err
    assert MSG not in out.out
    assert out.out == ""


def test_missing_url_writes_nothing(
    monkeypatch: pytest.MonkeyPatch, tmp_path: object
) -> None:
    import pathlib

    _run(monkeypatch, tmp_path, [], None)
    assert list(pathlib.Path(str(tmp_path)).iterdir()) == []


def test_empty_env_url_counts_as_missing(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: object,
    capsys: pytest.CaptureFixture[str],
) -> None:
    code = _run(monkeypatch, tmp_path, [], "")
    assert code == 2
    assert MSG in capsys.readouterr().err


def test_env_url_is_accepted(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: object,
    capsys: pytest.CaptureFixture[str],
) -> None:
    code = _run(monkeypatch, tmp_path, [], BAD_URL)
    assert MSG not in capsys.readouterr().err
    assert code != 2


def test_flag_url_is_accepted(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: object,
    capsys: pytest.CaptureFixture[str],
) -> None:
    code = _run(monkeypatch, tmp_path, ["--database-url", BAD_URL], None)
    assert MSG not in capsys.readouterr().err
    assert code != 2
