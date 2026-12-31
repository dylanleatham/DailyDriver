import re
import subprocess
from datetime import date
from typing import Any

import pytest
from claude_fakes import BRANDS, envelope, fixed_clock

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


@pytest.mark.parametrize("answer", [{}, {"models": "x"}])
def test_listing_without_models_list_warns_and_yields_nothing(
    answer: dict[str, Any], capsys: pytest.CaptureFixture[str]
) -> None:
    def runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
        prompt = argv[2]
        brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
        if brand == "Buick":
            return subprocess.CompletedProcess(argv, 0, envelope(answer), "")
        return subprocess.CompletedProcess(argv, 0, envelope({"models": []}), "")

    provider = ClaudeCodeProvider(runner=runner, clock=fixed_clock(date(2027, 1, 15)))
    cars = list(provider.cars())
    captured = capsys.readouterr()
    assert cars == []
    assert (
        captured.err == "populate: warning: listing failed for Buick: no models list\n"
    )
    assert captured.out == ""
