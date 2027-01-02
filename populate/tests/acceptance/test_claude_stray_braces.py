import re
import subprocess
from datetime import date

from claude_fakes import BRANDS, GOOD_DETAIL, envelope, fixed_clock

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider

LISTING_TEXT = (
    'Note {see below} ```json\n{"models": [{"name": "Regal", "category": "production", '
    '"us_market": true}]}\n``` {end}'
)


def _runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
    prompt = argv[2]
    brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
    if brand == "Buick" and "Regal" in prompt:
        out = envelope(GOOD_DETAIL)
    elif brand == "Buick":
        out = envelope(LISTING_TEXT)
    else:
        out = envelope({"models": []})
    return subprocess.CompletedProcess(argv, 0, out, "")


def test_fenced_block_read_despite_stray_braces() -> None:
    provider = ClaudeCodeProvider(runner=_runner, clock=fixed_clock(date(2027, 1, 15)))
    cars = list(provider.cars())
    assert [c.name for c in cars if c.brand == "Buick"] == ["Regal"]
