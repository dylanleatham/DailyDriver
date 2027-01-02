from typing import Any

import pytest
from claude_fakes import GOOD_DETAIL, FakeClaude, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider

_MISSING = object()


@pytest.mark.parametrize("value", [_MISSING, None, 5])
def test_bad_summary_gives_empty_string(value: Any) -> None:
    detail = {k: v for k, v in GOOD_DETAIL.items() if k != "summary"}
    if value is not _MISSING:
        detail["summary"] = value
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(ClaudeCodeProvider(runner=fake).cars())
    assert len(cars) == 1
    car = cars[0]
    assert car.summary == ""
    assert car.year_introduced == GOOD_DETAIL["year_introduced"]
    assert car.kind == GOOD_DETAIL["kind"]
    assert car.fact_sources == GOOD_DETAIL["fact_sources"]
