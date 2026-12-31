import re
import subprocess
from collections.abc import Callable
from datetime import date

import pytest
from claude_fakes import BRANDS, envelope, fixed_clock

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def _make_runner(
    buick_stdout: str,
) -> Callable[[list[str], float], subprocess.CompletedProcess[str]]:
    def runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
        prompt = argv[2]
        brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
        if brand == "Buick":
            return subprocess.CompletedProcess(argv, 0, buick_stdout, "")
        return subprocess.CompletedProcess(argv, 0, envelope({"models": []}), "")

    return runner


@pytest.mark.parametrize("stdout", ["[]", '{"is_error": false}', '{"result": 5}'])
def test_listing_not_envelope_warns_and_yields_nothing(
    stdout: str, capsys: pytest.CaptureFixture[str]
) -> None:
    provider = ClaudeCodeProvider(
        runner=_make_runner(stdout), clock=fixed_clock(date(2027, 1, 15))
    )
    cars = list(provider.cars())
    captured = capsys.readouterr()
    assert cars == []
    assert (
        captured.err
        == "populate: warning: listing failed for Buick: output is not a claude "
        "envelope\n"
    )
