"""Research provider that runs Claude Code headless with web research."""

import json
import re
import subprocess
import sys
import unicodedata
from collections.abc import Callable, Iterator, Sequence
from datetime import date
from typing import Any
from urllib.parse import urlparse

from dailydriver_populate.providers import CarRecord, PhotoFile

GM_BRANDS: tuple[str, ...] = (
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

Runner = Callable[[list[str], float], subprocess.CompletedProcess[str]]

TIMEOUT = 300.0
_FENCE = re.compile(r"```(?:json)?\s*(.*?)```", re.DOTALL | re.IGNORECASE)


class ClaudeNotFoundError(RuntimeError):
    """The claude command is not installed."""


class _Failed(Exception):
    """An answer that cannot be used."""


def run_command(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        argv,
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
        shell=False,
    )


def no_photo(brand: str, name: str) -> PhotoFile:
    return PhotoFile(data=b"", ext="jpg", source_url=None, credit=None, license=None)


def slugify(brand: str, name: str) -> str:
    text = unicodedata.normalize("NFKD", f"{brand} {name}")
    text = text.encode("ascii", "ignore").decode("ascii").lower()
    return re.sub(r"[^a-z0-9]+", "-", text).strip("-")


def _listing_prompt(brand: str) -> str:
    return (
        f"Use web research to list every {brand} car, truck and SUV that GM sold "
        f"in the US market, current and past: one entry per model, no "
        f'generations. For each give name, category ("production", "concept" '
        f'or "commercial") and us_market (true or false). Reply with only a '
        f'JSON object, no prose: {{"models": [{{"name": str, "category": str, '
        f'"us_market": bool}}]}}'
    )


def _detail_prompt(brand: str, name: str) -> str:
    return (
        f"Use web research on the {brand} {name}. Reply with only a JSON object, "
        f'no prose: {{"summary": a short summary, "year_introduced": int, '
        f'"kind": str such as "Sports car", "in_production": bool, '
        f'"new_price_usd": current US new-car price as int or null, '
        f'"price_source_url": URL of the price or null, '
        f'"fact_sources": [URLs of sources for the facts]}}'
    )


def _http_url(value: object) -> str | None:
    if not isinstance(value, str):
        return None
    parsed = urlparse(value.strip())
    if parsed.scheme in ("http", "https") and parsed.netloc:
        return value.strip()
    return None


def _json_object(text: str) -> Any:
    text = text.strip()
    candidates = [text]
    match = _FENCE.search(text)
    if match:
        candidates.append(match.group(1).strip())
    start, end = text.find("{"), text.rfind("}")
    if 0 <= start < end:
        candidates.append(text[start : end + 1])
    for candidate in candidates:
        try:
            parsed = json.loads(candidate)
        except ValueError:
            continue
        if isinstance(parsed, dict):
            return parsed
    raise _Failed("no JSON object in result")


class ClaudeCodeProvider:
    name = "claude-code"

    def __init__(
        self,
        runner: Runner | None = None,
        clock: Callable[[], date] | None = None,
        photo_for: Callable[[str, str], PhotoFile] | None = None,
        brands: Sequence[str] = GM_BRANDS,
    ) -> None:
        self._runner = runner
        self._clock = clock or date.today
        self._photo_for = photo_for or no_photo
        self._brands = tuple(brands)

    def slug(self, brand: str, name: str) -> str:
        return slugify(brand, name)

    def _ask(self, prompt: str) -> dict[str, Any]:
        argv = [
            "claude",
            "-p",
            prompt,
            "--output-format",
            "json",
            "--allowedTools",
            "WebSearch,WebFetch",
        ]
        runner = self._runner if self._runner is not None else run_command
        try:
            done = runner(argv, TIMEOUT)
        except FileNotFoundError as err:
            raise ClaudeNotFoundError(
                "claude command not found: install Claude Code and sign in"
            ) from err
        except subprocess.TimeoutExpired as err:
            raise _Failed("timed out") from err
        if done.returncode != 0:
            raise _Failed(f"claude exited with status {done.returncode}")
        try:
            envelope = json.loads(done.stdout)
        except ValueError as err:
            raise _Failed("output is not JSON") from err
        if not isinstance(envelope, dict) or not isinstance(
            envelope.get("result"), str
        ):
            raise _Failed("output is not a claude envelope")
        if envelope.get("is_error") is True:
            raise _Failed("claude reported an error")
        answer: dict[str, Any] = _json_object(envelope["result"])
        return answer

    def _list_models(self, brand: str) -> list[str]:
        try:
            answer = self._ask(_listing_prompt(brand))
        except _Failed as err:
            print(
                f"populate: warning: listing failed for {brand}: {err}",
                file=sys.stderr,
            )
            return []
        models = answer.get("models")
        if not isinstance(models, list):
            print(
                f"populate: warning: listing failed for {brand}: no models list",
                file=sys.stderr,
            )
            return []
        names: list[str] = []
        for entry in models:
            if (
                isinstance(entry, dict)
                and entry.get("category") == "production"
                and entry.get("us_market") is True
                and isinstance(entry.get("name"), str)
                and entry["name"].strip()
            ):
                names.append(entry["name"].strip())
        return names

    def _record(self, brand: str, name: str, as_of: date) -> CarRecord:
        slug = slugify(brand, name)
        try:
            answer = self._ask(_detail_prompt(brand, name))
        except _Failed:
            return CarRecord(
                slug, brand, name, "", None, "", False, None, None, None, [],
                no_photo(brand, name),
            )  # fmt: skip
        summary = answer.get("summary")
        year = answer.get("year_introduced")
        kind = answer.get("kind")
        in_production = answer.get("in_production") is True
        price = answer.get("new_price_usd")
        if isinstance(price, float) and price.is_integer():
            price = int(price)
        valid_price = (
            isinstance(price, int) and not isinstance(price, bool) and price > 0
        )
        source = _http_url(answer.get("price_source_url"))
        keep_price = in_production and valid_price and source is not None
        raw_sources = answer.get("fact_sources")
        sources: list[str] = []
        for item in raw_sources if isinstance(raw_sources, list) else []:
            url = _http_url(item)
            if url is not None and url not in sources:
                sources.append(url)
        return CarRecord(
            slug=slug,
            brand=brand,
            name=name,
            summary=summary.strip() if isinstance(summary, str) else "",
            year_introduced=year
            if isinstance(year, int) and not isinstance(year, bool)
            else None,
            kind=kind.strip() if isinstance(kind, str) else "",
            in_production=in_production,
            new_price_usd=price if keep_price else None,
            price_as_of=as_of if keep_price else None,
            price_source_url=source if keep_price else None,
            fact_sources=sources,
            photo=self._photo_for(brand, name),
        )

    def cars(self) -> Iterator[CarRecord]:
        as_of = self._clock()
        seen: set[str] = set()
        for brand in self._brands:
            for name in self._list_models(brand):
                slug = slugify(brand, name)
                if slug in seen:
                    continue
                seen.add(slug)
                yield self._record(brand, name, as_of)
