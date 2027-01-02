"""Shared fakes for Claude Code provider tests: a recording runner and a fixed clock."""

import json
import re
import subprocess
from collections.abc import Callable
from datetime import date
from typing import Any

BRANDS = (
    "Chevrolet",
    "GMC",
    "Cadillac",
    "Buick",
    "Pontiac",
    "Oldsmobile",
    "Saturn",
    "Hummer",
    "Geo",
)

GOOD_DETAIL: dict[str, Any] = {
    "summary": "A summary.",
    "year_introduced": 1960,
    "kind": "Sedan",
    "in_production": True,
    "new_price_usd": 30000,
    "price_source_url": "https://example.com/price",
    "fact_sources": ["https://example.com/facts"],
}


def envelope(result: Any) -> str:
    """Claude Code's JSON envelope around a model answer (dict -> JSON text)."""
    text = result if isinstance(result, str) else json.dumps(result)
    return json.dumps({"type": "result", "is_error": False, "result": text})


def fixed_clock(day: date) -> Callable[[], date]:
    return lambda: day


def model(
    name: str, category: str = "production", us_market: bool = True
) -> dict[str, Any]:
    return {"name": name, "category": category, "us_market": us_market}


class FakeClaude:
    """Runner fake. listings: brand -> list of model dicts. details: (brand, name)
    -> dict, a ready CompletedProcess, or a raw stdout str; unlisted models get
    GOOD_DETAIL. A prompt naming a listed model is a detail call, any other is a
    listing call."""

    def __init__(
        self,
        listings: dict[str, list[dict[str, Any]]] | None = None,
        details: dict[tuple[str, str], Any] | None = None,
    ) -> None:
        self.listings: dict[str, list[dict[str, Any]]] = listings or {}
        self.details: dict[tuple[str, str], Any] = details or {}
        self.calls: list[list[str]] = []

    def __call__(
        self, argv: list[str], timeout: float
    ) -> subprocess.CompletedProcess[str]:
        self.calls.append(list(argv))
        prompt = argv[2]
        brand = next(b for b in BRANDS if re.search(rf"\b{b}\b", prompt))
        for m in self.listings.get(brand, []):
            if m["name"] in prompt:
                answer = self.details.get((brand, m["name"]), GOOD_DETAIL)
                if isinstance(answer, subprocess.CompletedProcess):
                    return answer
                stdout = answer if isinstance(answer, str) else envelope(answer)
                return subprocess.CompletedProcess(argv, 0, stdout, "")
        out = envelope({"models": self.listings.get(brand, [])})
        return subprocess.CompletedProcess(argv, 0, out, "")

    def prompts(self) -> list[str]:
        return [c[2] for c in self.calls]

    def detail_calls(self) -> list[list[str]]:
        names = [m["name"] for ms in self.listings.values() for m in ms]
        return [c for c in self.calls if any(n in c[2] for n in names)]
