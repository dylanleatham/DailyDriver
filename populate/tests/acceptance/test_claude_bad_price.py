from datetime import date

import pytest
from claude_fakes import GOOD_DETAIL, FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


@pytest.mark.parametrize("price", [None, True, 0, -5, 30000.5, "30000"])
def test_non_positive_whole_price_gives_no_price(price: object) -> None:
    detail = {**GOOD_DETAIL, "in_production": True, "new_price_usd": price}
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(
        ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars()
    )
    assert len(cars) == 1
    car = cars[0]
    assert car.new_price_usd is None
    assert car.price_as_of is None
    assert car.price_source_url is None
    assert car.summary == GOOD_DETAIL["summary"]
    assert car.year_introduced == GOOD_DETAIL["year_introduced"]
    assert car.kind == GOOD_DETAIL["kind"]
