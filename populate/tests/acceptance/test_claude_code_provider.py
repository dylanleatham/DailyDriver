import json
from collections.abc import Callable
from datetime import date
from typing import Any

from claude_fakes import BRANDS, GOOD_DETAIL, FakeClaude, envelope, fixed_clock, model

from dailydriver_populate.providers import CarRecord, get_provider
from dailydriver_populate.providers.claude_code import ClaudeCodeProvider, slugify
from dailydriver_populate.providers.fixture import FixtureProvider

DAY = date(2027, 1, 15)


def _cars(fake: FakeClaude, clock: Callable[[], date] | None = None) -> list[CarRecord]:
    return list(ClaudeCodeProvider(runner=fake, clock=clock or fixed_clock(DAY)).cars())


def _one(
    detail: Any,
    brand: str = "Chevrolet",
    name: str = "Corvette",
    clock: Callable[[], date] | None = None,
) -> CarRecord:
    fake = FakeClaude({brand: [model(name)]}, {(brand, name): detail})
    cars = _cars(fake, clock)
    assert len(cars) == 1
    return cars[0]


def test_get_provider_claude() -> None:
    p = get_provider("claude-code")
    assert p.name == "claude-code"
    assert callable(p.cars)
    assert isinstance(get_provider("fixture"), FixtureProvider)


def test_argv_headless() -> None:
    fake = FakeClaude({"Chevrolet": [model("Corvette")]})
    _cars(fake)
    assert len(fake.calls) == 10
    for argv in fake.calls:
        assert argv[0] == "claude"
        assert argv[argv.index("-p") + 1].strip()
        assert argv[argv.index("--output-format") + 1] == "json"
        tools = argv[argv.index("--allowedTools") + 1]
        assert "WebSearch" in tools and "WebFetch" in tools


def test_one_listing_per_brand() -> None:
    fake = FakeClaude()
    assert _cars(fake) == []
    assert len(fake.calls) == 9
    for brand, argv in zip(BRANDS, fake.calls, strict=True):
        prompt = argv[2]
        assert brand in prompt
        for other in BRANDS:
            if other != brand:
                assert other not in prompt


def test_concept_commercial_excluded() -> None:
    models = [
        model("Corvette"),
        model("Mako Shark", "concept"),
        model("Express", "commercial"),
    ]
    fake = FakeClaude({"Chevrolet": models})
    assert [c.name for c in _cars(fake)] == ["Corvette"]
    assert not any("Mako Shark" in p or "Express" in p for p in fake.prompts())


def test_non_us_excluded() -> None:
    fake = FakeClaude({"Buick": [model("Regal"), model("Excelle", us_market=False)]})
    assert [c.name for c in _cars(fake)] == ["Regal"]
    assert not any("Excelle" in p for p in fake.prompts())


def test_detail_fields() -> None:
    detail = {
        "summary": "S",
        "year_introduced": 1953,
        "kind": "Sports car",
        "in_production": True,
        "new_price_usd": 68300,
        "price_source_url": "https://www.chevrolet.com/performance/corvette",
        "fact_sources": ["https://en.wikipedia.org/wiki/Chevrolet_Corvette"],
    }
    c = _one(detail)
    assert (c.brand, c.name, c.slug) == ("Chevrolet", "Corvette", "chevrolet-corvette")
    assert (c.summary, c.year_introduced, c.kind, c.in_production) == (
        "S",
        1953,
        "Sports car",
        True,
    )
    assert c.new_price_usd == 68300
    assert c.price_source_url == "https://www.chevrolet.com/performance/corvette"
    assert c.fact_sources == ["https://en.wikipedia.org/wiki/Chevrolet_Corvette"]


def test_fact_sources_filtered() -> None:
    src = [
        "https://a.example/x",
        "not a url",
        "ftp://b.example/y",
        "https://a.example/x",
    ]
    assert _one({**GOOD_DETAIL, "fact_sources": src}).fact_sources == [
        "https://a.example/x"
    ]


def test_price_needs_source() -> None:
    missing = {k: v for k, v in GOOD_DETAIL.items() if k != "price_source_url"}
    bad = {**GOOD_DETAIL, "price_source_url": "not a url"}
    for detail in (missing, bad):
        c = _one(detail)
        assert (c.new_price_usd, c.price_as_of, c.price_source_url) == (
            None,
            None,
            None,
        )
        assert c.summary == GOOD_DETAIL["summary"]
        assert c.year_introduced == GOOD_DETAIL["year_introduced"]
        assert c.kind == GOOD_DETAIL["kind"]


def test_price_as_of_clock() -> None:
    c = _one(GOOD_DETAIL, clock=fixed_clock(date(2027, 1, 15)))
    assert c.price_as_of == date(2027, 1, 15)
    assert c.new_price_usd == 30000
    assert c.price_source_url == "https://example.com/price"


def test_not_in_production_no_price() -> None:
    detail = {**GOOD_DETAIL, "in_production": False, "new_price_usd": 25000}
    c = _one(detail)
    assert c.in_production is False
    assert (c.new_price_usd, c.price_as_of, c.price_source_url) == (None, None, None)


def test_slug_stable() -> None:
    expected = {
        "Corvette": "chevrolet-corvette",
        "Silverado 1500": "chevrolet-silverado-1500",
        "El Camino": "chevrolet-el-camino",
    }
    a, b = (
        ClaudeCodeProvider(runner=FakeClaude()),
        ClaudeCodeProvider(runner=FakeClaude()),
    )
    for name, slug in expected.items():
        assert a.slug("Chevrolet", name) == slug
        assert b.slug("Chevrolet", name) == slug
        assert slugify("Chevrolet", name) == slug


def test_duplicate_model_once() -> None:
    fake = FakeClaude({"Pontiac": [model("GTO"), model("GTO")]})
    assert [c.slug for c in _cars(fake)] == ["pontiac-gto"]
    assert len(fake.detail_calls()) == 1


def test_envelope_bare_and_fenced() -> None:
    bare = _one(GOOD_DETAIL)
    fenced_text = "```json\n" + json.dumps(GOOD_DETAIL) + "\n```"
    assert _one(envelope(fenced_text)) == bare
