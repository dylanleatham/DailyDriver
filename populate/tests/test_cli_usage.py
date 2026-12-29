import pytest

from dailydriver_populate import cli


def _run_missing_provider(
    capsys: pytest.CaptureFixture[str], monkeypatch: pytest.MonkeyPatch
) -> tuple[int, str, str]:
    monkeypatch.setenv("DATABASE_URL", "postgres://u:p@127.0.0.1:1/x")
    monkeypatch.setenv("PHOTO_DIR", "/tmp/dailydriver-usage-photos")
    try:
        code = cli.main([])
    except SystemExit as exc:
        code = exc.code if isinstance(exc.code, int) else 1
    captured = capsys.readouterr()
    return code, captured.out, captured.err


def test_missing_provider_exits_two(
    capsys: pytest.CaptureFixture[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    code, _out, _err = _run_missing_provider(capsys, monkeypatch)
    assert code == 2


def test_missing_provider_usage_on_stderr(
    capsys: pytest.CaptureFixture[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    _code, out, err = _run_missing_provider(capsys, monkeypatch)
    assert err.startswith("usage: dailydriver_populate")
    assert "usage:" not in out
    assert "--provider" in err
