import re
import subprocess
from datetime import date

import pytest
from claude_fakes import BRANDS, envelope, fixed_clock

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def _runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
    prompt = argv[2]
    brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
    if brand == "Buick":
        return subprocess.CompletedProcess(argv, 1, "", "boom")
    return subprocess.CompletedProcess(argv, 0, envelope({"models": []}), "")


def test_listing_exit1_warns_and_yields_nothing(
    capsys: pytest.CaptureFixture[str],
) -> None:
    provider = ClaudeCodeProvider(runner=_runner, clock=fixed_clock(date(2027, 1, 15)))
    cars = list(provider.cars())
    captured = capsys.readouterr()
    assert cars == []
    assert (
        captured.err
        == "populate: warning: listing failed for Buick: claude exited with status 1\n"
    )
