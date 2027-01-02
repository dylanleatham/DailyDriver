"""Providers of car records for the populate CLI."""

from collections.abc import Iterable
from dataclasses import dataclass
from datetime import date
from typing import Protocol


@dataclass(frozen=True)
class PhotoFile:
    data: bytes
    ext: str
    source_url: str | None
    credit: str | None
    license: str | None


@dataclass(frozen=True)
class CarResearch:
    slug: str
    brand: str
    name: str
    summary: str
    year_introduced: int | None
    kind: str
    in_production: bool
    new_price_usd: int | None
    price_as_of: date | None
    price_source_url: str | None
    fact_sources: list[str]
    photo: PhotoFile | None


CarRecord = CarResearch


class Provider(Protocol):
    name: str

    def cars(self) -> Iterable[CarResearch]: ...


def get_provider(name: str) -> Provider:
    """Return the provider called name; ValueError if there is none."""
    if name == "fixture":
        from dailydriver_populate.providers.fixture import FixtureProvider

        return FixtureProvider()
    if name == "claude-code":
        from dailydriver_populate.providers.claude_code import ClaudeCodeProvider

        return ClaudeCodeProvider()
    raise ValueError(f"unknown provider: {name}")
