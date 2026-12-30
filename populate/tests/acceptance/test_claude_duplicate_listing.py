from claude_fakes import FakeClaude, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_duplicate_listing_entry_does_not_stop_brand() -> None:
    fake = FakeClaude({"Pontiac": [model("GTO"), model("GTO"), model("Firebird")]})
    cars = list(ClaudeCodeProvider(runner=fake).cars())
    assert [c.slug for c in cars] == ["pontiac-gto", "pontiac-firebird"]
    assert len(fake.detail_calls()) == 2
