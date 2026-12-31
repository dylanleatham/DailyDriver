"""The fixture provider: bundled, plainly fake cars. No network."""

import json
import struct
import zlib
from collections.abc import Iterable
from dataclasses import dataclass
from importlib import resources

from dailydriver_populate.providers import CarResearch, PhotoFile

_SIZE = 16


def make_png(color: tuple[int, int, int]) -> bytes:
    """A small solid-colour PNG, built in memory."""

    def chunk(kind: bytes, body: bytes) -> bytes:
        crc = zlib.crc32(kind + body)
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", crc)

    row = b"\x00" + bytes(color) * _SIZE
    header = struct.pack(">IIBBBBB", _SIZE, _SIZE, 8, 2, 0, 0, 0)
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", header)
        + chunk(b"IDAT", zlib.compress(row * _SIZE))
        + chunk(b"IEND", b"")
    )


@dataclass(frozen=True)
class FixtureCar(CarResearch):
    """A fixture car always has a photo."""

    photo: PhotoFile


class FixtureProvider:
    name = "fixture"

    def cars(self) -> Iterable[FixtureCar]:
        text = (
            resources.files("dailydriver_populate") / "fixtures" / "cars.json"
        ).read_text(encoding="utf-8")
        for item in json.loads(text):
            r, g, b = item["color"]
            photo = PhotoFile(
                data=make_png((r, g, b)),
                ext="png",
                source_url=None,
                credit=item["credit"],
                license=item["license"],
            )
            yield FixtureCar(
                slug=item["slug"],
                brand=item["brand"],
                name=item["name"],
                summary=item["summary"],
                year_introduced=item["year_introduced"],
                kind=item["kind"],
                in_production=item["in_production"],
                new_price_usd=None,
                price_as_of=None,
                price_source_url=None,
                fact_sources=[],
                photo=photo,
            )
