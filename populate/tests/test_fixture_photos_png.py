"""Fixture photos are valid 16x16 8-bit RGB PNGs filled with the car's color."""

import json
import re
import struct
import zlib
from importlib import resources
from typing import Any

from dailydriver_populate.providers.fixture import FixtureProvider

_SIG = b"\x89PNG\r\n\x1a\n"
PNG_SIG = _SIG
CHANNELS = {0: 1, 2: 3, 3: 1, 4: 2, 6: 4}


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
    if (
        isinstance(v, (list, tuple))
        and len(v) == 3
        and all(isinstance(x, int) for x in v)
    ):
        return (v[0], v[1], v[2])
    return None


def _fixture_colors() -> dict[str, tuple[int, int, int]]:
    text = (
        resources.files("dailydriver_populate") / "fixtures" / "cars.json"
    ).read_text()
    doc = json.loads(text)
    items = (
        doc
        if isinstance(doc, list)
        else next(v for v in doc.values() if isinstance(v, list))
    )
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


def fixture_png_chunks(data: bytes) -> list[tuple[bytes, bytes]]:
    assert data[:8] == PNG_SIG
    pos = 8
    chunks = []
    while pos < len(data):
        length = struct.unpack(">I", data[pos : pos + 4])[0]
        ctype = data[pos + 4 : pos + 8]
        body = data[pos + 8 : pos + 8 + length]
        crc_bytes = data[pos + 8 + length : pos + 12 + length]
        assert len(crc_bytes) == 4
        crc = struct.unpack(">I", crc_bytes)[0]
        assert crc == zlib.crc32(ctype + body) & 0xFFFFFFFF, ctype
        chunks.append((ctype, body))
        pos += 12 + length
    assert pos == len(data)
    return chunks


def fixture_png_pixels(data: bytes) -> tuple[int, int, list[bytes]]:
    chunks = fixture_png_chunks(data)
    ihdr = chunks[0][1]
    w, h, depth, ctype, _comp, _flt, interlace = struct.unpack(">IIBBBBB", ihdr)
    assert depth == 8 and interlace == 0 and ctype in CHANNELS
    bpp = CHANNELS[ctype]
    raw = zlib.decompress(b"".join(b for t, b in chunks if t == b"IDAT"))
    stride = w * bpp
    assert len(raw) == h * (stride + 1)
    rows: list[bytearray] = []
    prev = bytearray(stride)
    for y in range(h):
        off = y * (stride + 1)
        f = raw[off]
        cur = bytearray(raw[off + 1 : off + 1 + stride])
        for i in range(stride):
            a = cur[i - bpp] if i >= bpp else 0
            b = prev[i]
            c = prev[i - bpp] if i >= bpp else 0
            if f == 1:
                cur[i] = (cur[i] + a) & 255
            elif f == 2:
                cur[i] = (cur[i] + b) & 255
            elif f == 3:
                cur[i] = (cur[i] + (a + b) // 2) & 255
            elif f == 4:
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                pr = a if pa <= pb and pa <= pc else (b if pb <= pc else c)
                cur[i] = (cur[i] + pr) & 255
            else:
                assert f == 0
        rows.append(cur)
        prev = cur
    pixels = []
    for row in rows:
        for x in range(w):
            pixels.append(bytes(row[x * bpp : (x + 1) * bpp]))
    return w, h, pixels


def test_fixture_photos_are_valid_png_chunks() -> None:
    cars = list(FixtureProvider().cars())
    assert len(cars) >= 3
    for car in cars:
        assert car.photo.ext == "png"
        chunks = fixture_png_chunks(car.photo.data)
        assert [t for t, _ in chunks] == [b"IHDR", b"IDAT", b"IEND"]
        assert len(chunks[0][1]) == 13
        assert chunks[2][1] == b""


def test_fixture_photos_are_16x16_solid_color() -> None:
    for car in FixtureProvider().cars():
        w, h, pixels = fixture_png_pixels(car.photo.data)
        assert (w, h) == (16, 16)
        assert len(pixels) == 256
        assert len(set(pixels)) == 1, car.slug
