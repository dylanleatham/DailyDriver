import json
import re
import subprocess
from datetime import date

import pytest

from claude_fakes import BRANDS, GOOD_DETAIL, FakeClaude, envelope, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def _error_envelope(result: object) -> str:
    return json.dumps({"is_error": True, "result": json.dumps(result)})


def test_is_error_listing_is_failed_answer(capsys: pytest.CaptureFixture[str]) -> None:
    bad = _error_envelope({"models": [model("Regal")]})

    def runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
        prompt = argv[2]
        brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
        if brand == "Buick":
            return subprocess.CompletedProcess(argv, 0, bad, "")
        return subprocess.CompletedProcess(argv, 0, envelope({"models": []}), "")

    provider = ClaudeCodeProvider(runner=runner, clock=fixed_clock(date(2027, 1, 15)))
    cars = list(provider.cars())
    captured = capsys.readouterr()
    assert cars == []
    assert (
        captured.err
        == "populate: warning: listing failed for Buick: claude reported an error\n"
    )


def test_is_error_detail_gives_placeholder() -> None:
    bad = subprocess.CompletedProcess(["claude"], 0, _error_envelope(GOOD_DETAIL), "")
    fake = FakeClaude({"Buick": [model("Regal")]}, {("Buick", "Regal"): bad})
    cars = list(
        ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars()
    )
    assert len(cars) == 1
    assert cars[0].slug == "buick-regal"
    assert cars[0].summary == ""
