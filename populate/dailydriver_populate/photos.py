"""Content-hash photo keys and the photo stores: a directory or a bucket."""

import hashlib
import os
import tempfile
from pathlib import Path
from typing import Any, Protocol

from dailydriver_populate.providers import CarRecord

CACHE_CONTROL = "public, max-age=31536000, immutable"
CONTENT_TYPES = {"jpg": "image/jpeg", "png": "image/png", "webp": "image/webp"}


def image_ext(data: bytes) -> str | None:
    """The image format from the leading bytes, or None if not JPEG/PNG/WebP."""
    if data[:3] == b"\xff\xd8\xff":
        return "jpg"
    if data[:8] == b"\x89PNG\r\n\x1a\n":
        return "png"
    if data[:4] == b"RIFF" and data[8:12] == b"WEBP":
        return "webp"
    return None


def content_key(data: bytes) -> str:
    ext = image_ext(data)
    if ext is None:
        raise ValueError("not a JPEG, PNG or WebP image")
    return f"{hashlib.sha256(data).hexdigest()}.{ext}"


def photo_key(record: CarRecord) -> str:
    return content_key(record.photo.data)


class PhotoWriter(Protocol):
    def put(self, key: str, data: bytes) -> None: ...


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


class BucketPhotoWriter:
    def __init__(self, bucket: str, client: Any) -> None:
        self.bucket = bucket
        self.client = client

    def put(self, key: str, data: bytes) -> None:
        content_type = CONTENT_TYPES.get(key.rpartition(".")[2])
        if content_type is None:
            raise ValueError(f"unsupported photo key: {key}")
        blob = self.client.bucket(self.bucket).blob(key)
        blob.cache_control = CACHE_CONTROL
        blob.upload_from_string(data, content_type=content_type)
