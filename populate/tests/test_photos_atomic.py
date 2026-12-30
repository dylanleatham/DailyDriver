import os
from pathlib import Path

import pytest

from dailydriver_populate.photos import DirPhotoWriter


def _record_replaces(monkeypatch: pytest.MonkeyPatch) -> list[tuple[Path, Path, bytes]]:
    calls: list[tuple[Path, Path, bytes]] = []
    real = os.replace

    def spy(src: str | os.PathLike[str], dst: str | os.PathLike[str]) -> None:
        calls.append((Path(src), Path(dst), Path(src).read_bytes()))
        real(src, dst)

    monkeypatch.setattr(os, "replace", spy)
    return calls


def test_temp_file_in_photo_dir(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    calls = _record_replaces(monkeypatch)
    DirPhotoWriter(tmp_path).put("abc-123.png", b"data")
    assert len(calls) == 1
    src, dst, content = calls[0]
    assert src.parent.resolve() == tmp_path.resolve()
    assert src.name.startswith(".tmp-")
    assert src.name != "abc-123.png"
    assert dst.resolve() == (tmp_path / "abc-123.png").resolve()
    assert content == b"data"


def test_only_final_file_left(tmp_path: Path) -> None:
    DirPhotoWriter(tmp_path).put("abc-123.png", b"data")
    assert [p.name for p in tmp_path.iterdir()] == ["abc-123.png"]
    assert (tmp_path / "abc-123.png").read_bytes() == b"data"


def test_creates_missing_dir(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    target = tmp_path / "a" / "b"
    calls = _record_replaces(monkeypatch)
    DirPhotoWriter(target).put("k.jpg", b"xyz")
    assert calls[0][0].parent.resolve() == target.resolve()
    assert [p.name for p in target.iterdir()] == ["k.jpg"]
    assert (target / "k.jpg").read_bytes() == b"xyz"


def test_overwrite_leaves_one_file(tmp_path: Path) -> None:
    writer = DirPhotoWriter(tmp_path)
    writer.put("k.png", b"one")
    writer.put("k.png", b"two")
    writer.put("j.png", b"three")
    assert sorted(p.name for p in tmp_path.iterdir()) == ["j.png", "k.png"]
    assert (tmp_path / "k.png").read_bytes() == b"two"


def test_each_write_uses_dir_temp(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    calls = _record_replaces(monkeypatch)
    writer = DirPhotoWriter(tmp_path)
    writer.put("a.png", b"1")
    writer.put("b.png", b"2")
    assert len(calls) == 2
    for (src, dst, _), key in zip(calls, ["a.png", "b.png"], strict=True):
        assert src.parent.resolve() == tmp_path.resolve()
        assert src.name.startswith(".tmp-")
        assert dst.name == key


def test_failed_replace_cleans_up(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    def boom(src: str | os.PathLike[str], dst: str | os.PathLike[str]) -> None:
        raise OSError("boom")

    monkeypatch.setattr(os, "replace", boom)
    with pytest.raises(OSError, match="boom"):
        DirPhotoWriter(tmp_path).put("k.png", b"data")
    assert not (tmp_path / "k.png").exists()
