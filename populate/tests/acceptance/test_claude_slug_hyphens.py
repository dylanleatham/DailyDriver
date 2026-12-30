from claude_fakes import FakeClaude

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider, slugify


def test_slug_no_trailing_hyphen() -> None:
    p = ClaudeCodeProvider(runner=FakeClaude())
    assert p.slug("Chevrolet", "Corvette!") == "chevrolet-corvette"
    assert slugify("Chevrolet", "Corvette!") == "chevrolet-corvette"


def test_slug_no_leading_hyphen() -> None:
    p = ClaudeCodeProvider(runner=FakeClaude())
    assert p.slug("Chevrolet", "(Camaro)") == "chevrolet-camaro"
    assert slugify("Chevrolet", "(Camaro)") == "chevrolet-camaro"
    assert not p.slug("Chevrolet", "(Camaro)").endswith("-")
