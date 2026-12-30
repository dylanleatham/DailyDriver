"""Writing photo files to PHOTO_DIR."""

import hashlib
import os
import tempfile
from pathlib import Path

from dailydriver_populate.providers import CarRecord


def photo_key(record: CarRecord) -> str:
    digest = hashlib.sha256(record.photo.data).hexdigest()[:12]
    return f"{record.slug}-{digest}.{record.photo.ext}"


class DirPhotoWriter:
    def __init__(self, dir: Path) -> None:
        self.dir = dir

    def put(self, key: str, data: bytes) -> None:
        """Write data to dir/key through a temporary file and a rename."""
        self.dir.mkdir(parents=True, exist_ok=True)
        fd, tmp = tempfile.mkstemp(dir=self.dir, prefix=".tmp-")
        try:
            with os.fdopen(fd, "wb") as f:
                f.write(data)
            os.chmod(tmp, 0o644)
            os.replace(tmp, self.dir / key)
        except BaseException:
            Path(tmp).unlink(missing_ok=True)
            raise
