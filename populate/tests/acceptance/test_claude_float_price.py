from datetime import date

from claude_fakes import GOOD_DETAIL, FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_whole_float_price_is_int() -> None:
    detail = {**GOOD_DETAIL, "in_production": True, "new_price_usd": 30000.0}
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(
        ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars()
    )
    assert len(cars) == 1
    car = cars[0]
    assert car.new_price_usd == 30000
    assert type(car.new_price_usd) is int
    assert car.price_as_of == date(2027, 1, 15)
    assert car.price_source_url == GOOD_DETAIL["price_source_url"]
