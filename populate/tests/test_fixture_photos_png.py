"""Fixture photos are valid 16x16 8-bit RGB PNGs filled with the car's color."""

import json
import re
import struct
import zlib
from importlib import resources
from typing import Any

from dailydriver_populate.providers.fixture import FixtureProvider

_SIG = b"\x89PNG\r\n\x1a\n"


def _chunks(data: bytes) -> list[tuple[bytes, bytes]]:
    assert data[:8] == _SIG
    pos, out = 8, []
    while pos < len(data):
        length, ctype = struct.unpack(">I4s", data[pos : pos + 8])
        body = data[pos + 8 : pos + 8 + length]
        (crc,) = struct.unpack(">I", data[pos + 8 + length : pos + 12 + length])
        assert crc == zlib.crc32(ctype + body) & 0xFFFFFFFF, f"bad CRC in {ctype!r}"
        out.append((ctype, body))
        pos += 12 + length
    assert pos == len(data), "trailing bytes"
    return out


def _color_value(v: Any) -> tuple[int, int, int] | None:
    if isinstance(v, str):
        m = re.fullmatch(r"#?([0-9a-fA-F]{6})", v.strip())
        if m:
            h = m.group(1)
            return (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16))
    if isinstance(v, (list, tuple)) and len(v) == 3 and all(isinstance(x, int) for x in v):
        return (v[0], v[1], v[2])
    return None


def _fixture_colors() -> dict[str, tuple[int, int, int]]:
    text = (resources.files("dailydriver_populate") / "fixtures" / "cars.json").read_text()
    doc = json.loads(text)
    items = doc if isinstance(doc, list) else next(v for v in doc.values() if isinstance(v, list))
    colors: dict[str, tuple[int, int, int]] = {}
    for item in items:
        for key, val in item.items():
            if "colo" in key.lower():
                c = _color_value(val)
                if c is not None:
                    colors[item["slug"]] = c
    return colors


def test_fixture_photos_are_valid_png() -> None:
    colors = _fixture_colors()
    cars = list(FixtureProvider().cars())
    assert len(cars) >= 3
    assert colors, "cars.json must give each car a color"
    for car in cars:
        data = car.photo.data
        assert car.photo.ext == "png"
        chunks = _chunks(data)
        assert [c[0] for c in chunks] == [b"IHDR", b"IDAT", b"IEND"]
        ihdr = chunks[0][1]
        assert len(ihdr) == 13
        assert struct.unpack(">IIBBBBB", ihdr) == (16, 16, 8, 2, 0, 0, 0)
        assert chunks[2][1] == b""
        raw = zlib.decompress(chunks[1][1])
        assert len(raw) == 16 * 49
        want = colors[car.slug]
        for row in range(16):
            line = raw[row * 49 : (row + 1) * 49]
            assert line[0] == 0
            assert line[1:] == bytes(want) * 16
