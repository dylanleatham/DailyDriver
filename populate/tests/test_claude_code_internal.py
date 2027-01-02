import json
import subprocess
from collections.abc import Callable
from datetime import date

import pytest

from dailydriver_populate.providers import get_provider
from dailydriver_populate.providers.claude_code import (
    ClaudeCodeProvider,
    ClaudeNotFoundError,
)


def _ok(result: str, is_error: bool = False) -> subprocess.CompletedProcess[str]:
    out = json.dumps({"result": result, "is_error": is_error})
    return subprocess.CompletedProcess([], 0, out, "")


Answer = subprocess.CompletedProcess[str] | Exception


def _provider(answers: Callable[[list[str]], Answer]) -> ClaudeCodeProvider:
    def runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
        a = answers(argv)
        if isinstance(a, Exception):
            raise a
        return a

    return ClaudeCodeProvider(
        runner=runner, clock=lambda: date(2027, 1, 1), brands=("Buick",)
    )


LISTING = '{"models": [{"name": "Regal", "category": "production", "us_market": true}]}'


def test_brace_slice_fallback_and_failed_detail_on_timeout_or_is_error() -> None:
    def answers(argv: list[str]) -> Answer:
        if "list" in argv[2]:
            return _ok("Here you go: " + LISTING + " done")
        return subprocess.TimeoutExpired(argv, 300)

    (rec,) = _provider(answers).cars()
    assert rec.name == "Regal" and rec.summary == ""
    (rec,) = _provider(
        lambda a: _ok(LISTING) if "list" in a[2] else _ok("{}", True)
    ).cars()
    assert rec.summary == ""


def test_listing_failure_warns(capsys: pytest.CaptureFixture[str]) -> None:
    assert list(_provider(lambda a: _ok("nope")).cars()) == []
    assert "listing failed for Buick" in capsys.readouterr().err


def test_missing_claude() -> None:
    with pytest.raises(ClaudeNotFoundError):
        list(_provider(lambda a: FileNotFoundError()).cars())


def test_get_provider_claude_code() -> None:
    assert get_provider("claude-code").name == "claude-code"
