"""Content-hash keys, the bucket writer and the one-store rule."""

import hashlib
from typing import Any

import pytest

from dailydriver_populate import cli
from dailydriver_populate.photos import BucketPhotoWriter, content_key, image_ext

PNG = b"\x89PNG\r\n\x1a\nrest"
JPG = b"\xff\xd8\xffrest"
WEBP = b"RIFF\x00\x00\x00\x00WEBPrest"
DB_URL = "postgres://u:p@127.0.0.1:1/db"


def test_image_ext() -> None:
    assert image_ext(PNG) == "png"
    assert image_ext(JPG) == "jpg"
    assert image_ext(WEBP) == "webp"
    assert image_ext(b"GIF89a") is None
    assert image_ext(b"") is None


def test_content_key() -> None:
    assert content_key(PNG) == hashlib.sha256(PNG).hexdigest() + ".png"
    with pytest.raises(ValueError):
        content_key(b"<html>")


class Blob:
    def __init__(self) -> None:
        self.cache_control: str | None = None
        self.uploaded: tuple[bytes, str] | None = None

    def upload_from_string(self, data: bytes, content_type: str) -> None:
        self.uploaded = (data, content_type)


class Bucket:
    def __init__(self, blobs: dict[str, Blob]) -> None:
        self.blobs = blobs

    def blob(self, key: str) -> Blob:
        return self.blobs.setdefault(key, Blob())


class Client:
    def __init__(self) -> None:
        self.blobs: dict[str, Blob] = {}

    def bucket(self, name: str) -> Any:
        return Bucket(self.blobs)


def test_bucket_writer() -> None:
    client = Client()
    BucketPhotoWriter("b", client).put("k.webp", b"d")
    blob = client.blobs["k.webp"]
    assert blob.uploaded == (b"d", "image/webp")
    assert blob.cache_control == "public, max-age=31536000, immutable"


def test_bucket_writer_bad_key() -> None:
    client = Client()
    with pytest.raises(ValueError):
        BucketPhotoWriter("b", client).put("k.gif", b"d")
    assert not client.blobs


def test_both_stores_is_usage_error(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    monkeypatch.delenv("PHOTO_BUCKET", raising=False)
    args = ["--provider", "fixture", "--database-url", DB_URL]
    args += ["--photo-dir", "x", "--photo-bucket", "b"]
    with pytest.raises(SystemExit) as exc:
        cli.main(args)
    assert exc.value.code == 2
    assert (
        "use only one of --photo-dir (PHOTO_DIR) and --photo-bucket (PHOTO_BUCKET)"
        in capsys.readouterr().err
    )
