import subprocess
from datetime import date

from claude_fakes import FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_failed_detail_placeholder() -> None:
    failed = subprocess.CompletedProcess(["claude"], 1, "", "boom")
    fake = FakeClaude({"Buick": [model("Regal")]}, {("Buick", "Regal"): failed})
    cars = list(
        ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars()
    )
    assert len(cars) == 1
    c = cars[0]
    assert c.slug == "buick-regal"
    assert c.brand == "Buick"
    assert c.name == "Regal"
    assert c.summary == ""
    assert c.year_introduced is None
    assert c.kind == ""
    assert c.in_production is False
    assert c.new_price_usd is None
    assert c.price_as_of is None
    assert c.price_source_url is None
    assert c.fact_sources == []
    assert isinstance(c.fact_sources, list)
    assert c.photo is not None
    assert isinstance(c.photo.data, bytes)
    assert c.photo.data == b""
