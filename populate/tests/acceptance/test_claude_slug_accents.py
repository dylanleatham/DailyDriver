from claude_fakes import FakeClaude

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider, slugify


def test_slug_accents_dropped() -> None:
    p = ClaudeCodeProvider(runner=FakeClaude())
    assert p.slug("Chevrolet", "Café Racer") == "chevrolet-cafe-racer"
    assert slugify("Chevrolet", "Café Racer") == "chevrolet-cafe-racer"


def test_slug_accents_ascii_only() -> None:
    p = ClaudeCodeProvider(runner=FakeClaude())
    s = p.slug("Chevrolet", "Éclair Ñandú Über")
    assert s == s.lower()
    assert s.isascii()
    assert s == "chevrolet-eclair-nandu-uber"
