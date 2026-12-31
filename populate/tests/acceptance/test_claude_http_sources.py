from datetime import date

from claude_fakes import GOOD_DETAIL, FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_plain_http_fact_source_kept() -> None:
    detail = {**GOOD_DETAIL, "fact_sources": ["http://a.example/x"]}
    fake = FakeClaude(
        {"Chevrolet": [model("Corvette")]}, {("Chevrolet", "Corvette"): detail}
    )
    cars = list(
        ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars()
    )
    assert len(cars) == 1
    assert cars[0].fact_sources == ["http://a.example/x"]
