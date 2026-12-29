"""Fixture photos are valid 16x16 8-bit RGB PNGs filled with the car's color."""

import json
import struct
import zlib
from importlib import resources
from typing import Any

from dailydriver_populate.providers.fixture import FixtureProvider

SIGNATURE = b"\x89PNG\r\n\x1a\n"
SIZE = 16


def _chunks(data: bytes) -> list[tuple[bytes, bytes]]:
    assert data[:8] == SIGNATURE
    pos = 8
    out: list[tuple[bytes, bytes]] = []
    while pos < len(data):
        (length,) = struct.unpack(">I", data[pos : pos + 4])
        ctype = data[pos + 4 : pos + 8]
        body = data[pos + 8 : pos + 8 + length]
        (crc,) = struct.unpack(">I", data[pos + 8 + length : pos + 12 + length])
        assert crc == zlib.crc32(ctype + body) & 0xFFFFFFFF, ctype
        out.append((ctype, body))
        pos += 12 + length
    assert pos == len(data)
    return out


def _color(value: Any) -> tuple[int, int, int]:
    if isinstance(value, str):
        h = value.lstrip("#")
        if len(h) == 3:
            h = "".join(c * 2 for c in h)
        return (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16))
    if isinstance(value, dict):
        lower = {k.lower(): v for k, v in value.items()}
        return (int(lower["r"]), int(lower["g"]), int(lower["b"]))
    r, g, b = value
    return (int(r), int(g), int(b))


def _colors_by_slug() -> dict[str, tuple[int, int, int]]:
    text = (
        resources.files("dailydriver_populate")
        .joinpath("fixtures/cars.json")
        .read_text(encoding="utf-8")
    )
    doc = json.loads(text)
    if isinstance(doc, dict):
        doc = doc.get("cars", next(iter(doc.values())))
    result: dict[str, tuple[int, int, int]] = {}
    for entry in doc:
        key = next(k for k in entry if k.lower() in ("color", "colour"))
        result[entry["slug"]] = _color(entry[key])
    return result


def test_fixture_photos_are_valid_rgb_pngs() -> None:
    colors = _colors_by_slug()
    cars = list(FixtureProvider().cars())
    assert len(cars) >= 3
    for car in cars:
        data = car.photo.data
        assert car.photo.ext.lstrip(".").lower() == "png"
        chunks = _chunks(data)
        assert [c[0] for c in chunks] == [b"IHDR", b"IDAT", b"IEND"]
        ihdr = chunks[0][1]
        assert len(ihdr) == 13
        width, height, depth, ctype, comp, filt, interlace = struct.unpack(
            ">IIBBBBB", ihdr
        )
        assert (width, height) == (SIZE, SIZE)
        assert (depth, ctype, comp, filt, interlace) == (8, 2, 0, 0, 0)
        assert chunks[2][1] == b""
        raw = zlib.decompress(chunks[1][1])
        row_len = 1 + SIZE * 3
        assert len(raw) == SIZE * row_len
        color = colors[car.slug]
        expected = bytes([0]) + bytes(color) * SIZE
        for y in range(SIZE):
            assert raw[y * row_len : (y + 1) * row_len] == expected, y
