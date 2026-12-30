import errno
import os
from pathlib import Path
from typing import Any

import pytest

from dailydriver_populate.photos import DirPhotoWriter


def _tmp_files(directory: Path) -> list[str]:
    return [p.name for p in directory.iterdir() if p.name.startswith(".tmp-")]


def test_put_reraises_original_oserror_and_leaves_no_tmp(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    photo_dir = tmp_path / "photos"
    writer = DirPhotoWriter(photo_dir)
    original = OSError(errno.EIO, "disk exploded")

    def failing_replace(src: Any, dst: Any, *args: Any, **kwargs: Any) -> None:
        # Someone else removes the temp file, then the replace fails.
        os.unlink(src)
        raise original

    monkeypatch.setattr(os, "replace", failing_replace)

    with pytest.raises(OSError) as excinfo:
        writer.put("car-abc.png", b"data")

    assert excinfo.value is original
    assert not isinstance(excinfo.value, FileNotFoundError)
    assert _tmp_files(photo_dir) == []
    assert not (photo_dir / "car-abc.png").exists()


def test_put_failure_removes_tmp_still_present(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    photo_dir = tmp_path / "photos"
    writer = DirPhotoWriter(photo_dir)

    def failing_replace(src: Any, dst: Any, *args: Any, **kwargs: Any) -> None:
        raise PermissionError(errno.EACCES, "denied")

    monkeypatch.setattr(os, "replace", failing_replace)

    with pytest.raises(PermissionError):
        writer.put("car-abc.png", b"data")

    assert _tmp_files(photo_dir) == []
    assert list(photo_dir.iterdir()) == []
