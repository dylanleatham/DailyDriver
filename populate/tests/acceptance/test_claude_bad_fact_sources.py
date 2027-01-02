from typing import Any

import pytest
from claude_fakes import GOOD_DETAIL, FakeClaude, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider

_MISSING = object()


@pytest.mark.parametrize("value", [_MISSING, None, "https://example.com/facts"])
def test_bad_fact_sources_give_empty_list(value: Any) -> None:
    detail = {k: v for k, v in GOOD_DETAIL.items() if k != "fact_sources"}
    if value is not _MISSING:
        detail["fact_sources"] = value
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(ClaudeCodeProvider(runner=fake).cars())
    assert len(cars) == 1
    car = cars[0]
    assert car.fact_sources == []
    assert car.summary == GOOD_DETAIL["summary"]
    assert car.year_introduced == GOOD_DETAIL["year_introduced"]
    assert car.kind == GOOD_DETAIL["kind"]
