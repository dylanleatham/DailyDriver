from typing import Any

import pytest
from claude_fakes import GOOD_DETAIL, FakeClaude, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider

_MISSING = object()


@pytest.mark.parametrize("value", [_MISSING, None, "1953", True, 1953.5])
def test_bad_year_gives_none(value: Any) -> None:
    detail = {k: v for k, v in GOOD_DETAIL.items() if k != "year_introduced"}
    if value is not _MISSING:
        detail["year_introduced"] = value
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(ClaudeCodeProvider(runner=fake).cars())
    assert len(cars) == 1
    car = cars[0]
    assert car.year_introduced is None
    assert car.summary == GOOD_DETAIL["summary"]
    assert car.kind == GOOD_DETAIL["kind"]
    assert car.fact_sources == GOOD_DETAIL["fact_sources"]
