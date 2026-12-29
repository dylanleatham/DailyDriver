import os
from pathlib import Path

import pytest

from dailydriver_populate.photos import DirPhotoWriter


@pytest.mark.parametrize("umask", [0o000, 0o022, 0o077, 0o277])
def test_put_writes_mode_0644(tmp_path: Path, umask: int) -> None:
    old = os.umask(umask)
    try:
        DirPhotoWriter(tmp_path / "photos").put("car-abc.jpg", b"data")
    finally:
        os.umask(old)
    path = tmp_path / "photos" / "car-abc.jpg"
    assert path.read_bytes() == b"data"
    assert path.stat().st_mode & 0o777 == 0o644
