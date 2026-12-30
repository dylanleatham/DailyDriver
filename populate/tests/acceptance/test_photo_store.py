import hashlib
import os
import re
import uuid
from collections.abc import Iterator
from dataclasses import replace
from pathlib import Path
from typing import Any

import httpx
import psycopg
import pytest

from dailydriver_populate import cli
from dailydriver_populate.catalog import Outcome, PostgresCatalog
from dailydriver_populate.photos import BucketPhotoWriter, DirPhotoWriter
from dailydriver_populate.providers import CarRecord
from dailydriver_populate.providers.fixture import FixtureProvider

PS_MIGRATIONS = Path(__file__).resolve().parents[3] / "internal" / "db" / "migrations"

PS_BODIES = {
    "jpg": b"\xff\xd8\xff\xe0" + b"jpeg-body-1",
    "png": b"\x89PNG\r\n\x1a\n" + b"png-body-2",
    "webp": b"RIFF" + b"\x10\x00\x00\x00" + b"WEBP" + b"webp-body-3",
}
PS_CT = {"jpg": "image/jpeg", "png": "image/png", "webp": "image/webp"}


def ps_record(slug: str, ext: str) -> CarRecord:
    base = next(iter(FixtureProvider().cars()))
    photo = replace(
        base.photo,
        data=PS_BODIES[ext],
        ext=ext,
        source_url="https://example.org/p",
        credit="Someone",
        license="CC BY 4.0",
    )
    return replace(base, slug=slug, photo=photo)


class PsProvider:
    name = "ps"

    def __init__(self, cars: list[CarRecord]) -> None:
        self._cars = cars

    def cars(self) -> list[CarRecord]:
        return self._cars


class PsCatalog:
    def __init__(self) -> None:
        self.rows: dict[str, tuple[CarRecord, str]] = {}

    def upsert(self, record: CarRecord, photo_key: str) -> Outcome:
        old = self.rows.get(record.slug)
        self.rows[record.slug] = (record, photo_key)
        if old is None:
            return "new"
        return "unchanged" if old == (record, photo_key) else "changed"


class PsBlob:
    def __init__(self, store: dict[tuple[str, str], Any], bucket: str, name: str):
        self._store, self._bucket, self.name = store, bucket, name
        self.cache_control: str | None = None

    def upload_from_string(self, data: bytes, content_type: str | None = None) -> None:
        self._store[(self._bucket, self.name)] = (data, content_type)


class PsBucket:
    def __init__(self, store: dict[tuple[str, str], Any], name: str) -> None:
        self._store, self._name = store, name

    def blob(self, name: str) -> PsBlob:
        return PsBlob(self._store, self._name, name)


class PsClient:
    def __init__(self) -> None:
        self.objects: dict[tuple[str, str], Any] = {}

    def bucket(self, name: str) -> PsBucket:
        return PsBucket(self.objects, name)


class PsFailingWriter:
    def put(self, key: str, data: bytes) -> None:
        raise OSError("disk full")


@pytest.fixture
def ps_db_url() -> Iterator[str]:
    base = os.environ.get("TEST_DATABASE_URL")
    if not base:
        pytest.skip("TEST_DATABASE_URL is not set")
    files = sorted(PS_MIGRATIONS.glob("*.sql"))
    if not files:
        pytest.skip("no migrations found")
    name = f"dd_test_{uuid.uuid4().hex[:16]}"
    with psycopg.connect(base, autocommit=True) as admin:
        admin.execute(f'CREATE DATABASE "{name}"')
    url = psycopg.conninfo.make_conninfo(base, dbname=name)
    try:
        with psycopg.connect(url, autocommit=True) as conn:
            for f in files:
                conn.execute(f.read_text(encoding="utf-8"))
        yield url
    finally:
        with psycopg.connect(base, autocommit=True) as admin:
            admin.execute(f'DROP DATABASE IF EXISTS "{name}" WITH (FORCE)')


def _clear_store_env(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("PHOTO_DIR", raising=False)
    monkeypatch.delenv("PHOTO_BUCKET", raising=False)


@pytest.mark.parametrize("ext", ["jpg", "png", "webp"])
def test_key_is_content_hash(ext: str, tmp_path: Path) -> None:
    body = PS_BODIES[ext]
    cat = PsCatalog()
    report = cli.run(PsProvider([ps_record("a", ext)]), cat, DirPhotoWriter(tmp_path))
    assert report.new == 1
    key = cat.rows["a"][1]
    assert key == hashlib.sha256(body).hexdigest() + "." + ext
    assert re.fullmatch(r"[0-9a-f]{64}\.(jpg|png|webp)", key)
    assert (tmp_path / key).read_bytes() == body


def test_rerun_stores_once(tmp_path: Path) -> None:
    cars = [ps_record("a", "jpg"), ps_record("b", "png"), ps_record("c", "webp")]
    cat = PsCatalog()
    w = DirPhotoWriter(tmp_path)
    cli.run(PsProvider(cars), cat, w)
    keys = {s: r[1] for s, r in cat.rows.items()}
    files = sorted(p.name for p in tmp_path.iterdir())
    again = cli.run(PsProvider(cars), cat, w)
    assert (again.new, again.changed, again.unchanged) == (0, 0, 3)
    assert {s: r[1] for s, r in cat.rows.items()} == keys
    assert sorted(p.name for p in tmp_path.iterdir()) == files
    assert sorted(keys.values()) == files


@pytest.mark.parametrize("ext", ["jpg", "png", "webp"])
def test_bucket_writer_uploads(
    ext: str, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.chdir(tmp_path)
    client = PsClient()
    cat = PsCatalog()
    report = cli.run(
        PsProvider([ps_record("a", ext)]), cat, BucketPhotoWriter("bkt", client)
    )
    assert report.new == 1
    key = cat.rows["a"][1]
    assert client.objects == {("bkt", key): (PS_BODIES[ext], PS_CT[ext])}
    assert list(tmp_path.iterdir()) == []


def test_main_bucket_uses_fake_client(
    ps_db_url: str, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.chdir(tmp_path)
    _clear_store_env(monkeypatch)
    client = PsClient()
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-bucket",
            "bkt",
        ],
        storage_client=client,
    )
    assert code == 0
    assert client.objects
    for (bucket, key), (data, ctype) in client.objects.items():
        assert bucket == "bkt"
        assert key.endswith(".png") and ctype == "image/png"
        assert hashlib.sha256(data).hexdigest() + ".png" == key
    assert list(tmp_path.iterdir()) == []


def test_main_bucket_from_env(
    ps_db_url: str, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.chdir(tmp_path)
    _clear_store_env(monkeypatch)
    monkeypatch.setenv("PHOTO_BUCKET", "envbkt")
    client = PsClient()
    code = cli.main(
        ["--provider", "fixture", "--database-url", ps_db_url],
        storage_client=client,
    )
    assert code == 0
    assert client.objects
    assert {b for b, _ in client.objects} == {"envbkt"}


@pytest.mark.parametrize("mode", ["both", "neither"])
def test_exactly_one_store(
    mode: str,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _clear_store_env(monkeypatch)

    def no_connect(*a: Any, **k: Any) -> None:
        pytest.fail("database connection attempted")

    monkeypatch.setattr(psycopg, "connect", no_connect)

    def no_http(request: httpx.Request) -> httpx.Response:
        pytest.fail("HTTP request made")

    args = ["--provider", "fixture", "--database-url", "postgresql://x/none"]
    if mode == "both":
        args += ["--photo-dir", str(tmp_path), "--photo-bucket", "b"]
    with pytest.raises(SystemExit) as e:
        cli.main(
            args,
            transport=httpx.MockTransport(no_http),
            storage_client=PsClient(),
        )
    assert e.value.code == 2
    err = capsys.readouterr().err
    assert "--photo-dir" in err and "--photo-bucket" in err
    assert list(tmp_path.iterdir()) == []


def test_exactly_one_store_env(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.setenv("PHOTO_DIR", str(tmp_path))
    monkeypatch.setenv("PHOTO_BUCKET", "b")
    with pytest.raises(SystemExit) as e:
        cli.main(["--provider", "fixture", "--database-url", "postgresql://x/none"])
    assert e.value.code == 2
    err = capsys.readouterr().err
    assert "--photo-dir" in err and "--photo-bucket" in err


def test_put_failure_writes_no_row(ps_db_url: str) -> None:
    with pytest.raises(OSError):
        with PostgresCatalog(ps_db_url) as cat:
            cli.run(PsProvider([ps_record("boom", "jpg")]), cat, PsFailingWriter())
    with psycopg.connect(ps_db_url) as conn:
        row = conn.execute("SELECT count(*) FROM cars WHERE slug = 'boom'").fetchone()
        assert row == (0,)


def test_put_failure_exit_code(
    ps_db_url: str,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _clear_store_env(monkeypatch)

    class Boom:
        def bucket(self, name: str) -> Any:
            raise RuntimeError("storage down")

    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-bucket",
            "b",
        ],
        storage_client=Boom(),
    )
    assert code == 1
    assert "populate: error:" in capsys.readouterr().err
    with psycopg.connect(ps_db_url) as conn:
        assert conn.execute("SELECT count(*) FROM cars").fetchone() == (0,)


def test_put_failure_keeps_existing_row(ps_db_url: str, tmp_path: Path) -> None:
    rec = ps_record("keep", "png")
    with PostgresCatalog(ps_db_url) as cat:
        cli.run(PsProvider([rec]), cat, DirPhotoWriter(tmp_path))
    sql = "SELECT name, photo_key FROM cars WHERE slug = 'keep'"
    with psycopg.connect(ps_db_url) as conn:
        before = conn.execute(sql).fetchone()
    photo = replace(rec.photo, data=PS_BODIES["jpg"], ext="jpg")
    changed = replace(rec, name="Different", photo=photo)
    with pytest.raises(OSError):
        with PostgresCatalog(ps_db_url) as cat:
            cli.run(PsProvider([changed]), cat, PsFailingWriter())
    with psycopg.connect(ps_db_url) as conn:
        after = conn.execute(sql).fetchone()
    assert before is not None and before == after


def test_fixture_offline(
    ps_db_url: str, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    _clear_store_env(monkeypatch)

    def no_http(request: httpx.Request) -> httpx.Response:
        pytest.fail(f"HTTP request made: {request.url}")

    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-dir",
            str(tmp_path),
        ],
        transport=httpx.MockTransport(no_http),
    )
    assert code == 0
    expected = {c.slug for c in FixtureProvider().cars()}
    with psycopg.connect(ps_db_url) as conn:
        rows = conn.execute(
            "SELECT slug, photo_key, photo_credit, photo_license FROM cars"
        ).fetchall()
    assert {r[0] for r in rows} == expected
    for _, key, credit, lic in rows:
        assert re.fullmatch(r"[0-9a-f]{64}\.png", key)
        assert credit and lic
        assert (tmp_path / key).is_file()


PS_GIF = b"GIF89a" + b"\x01\x00\x01\x00" + b"gif-body-4"


def ps_gif_record(slug: str) -> CarRecord:
    rec = ps_record(slug, "jpg")
    photo = replace(rec.photo, data=PS_GIF, ext="jpg", credit="Someone", license="CC0")
    return replace(rec, photo=photo)


def test_non_image_photo_skipped_dir(tmp_path: Path) -> None:
    cat = PsCatalog()
    report = cli.run(PsProvider([ps_gif_record("gif")]), cat, DirPhotoWriter(tmp_path))
    assert report.skipped == 1
    assert (report.new, report.changed, report.unchanged) == (0, 0, 0)
    assert "gif" not in cat.rows
    assert list(tmp_path.iterdir()) == []


def test_non_image_photo_skipped_bucket() -> None:
    cat = PsCatalog()
    client = PsClient()
    good = ps_record("good", "png")
    report = cli.run(
        PsProvider([ps_gif_record("gif"), good]), cat, BucketPhotoWriter("bkt", client)
    )
    assert report.skipped == 1 and report.new == 1
    assert set(cat.rows) == {"good"}
    assert list(client.objects) == [("bkt", cat.rows["good"][1])]


def test_non_image_photo_skipped_db(ps_db_url: str, tmp_path: Path) -> None:
    with PostgresCatalog(ps_db_url) as cat:
        report = cli.run(
            PsProvider([ps_gif_record("gif")]), cat, DirPhotoWriter(tmp_path)
        )
    assert report.skipped == 1
    with psycopg.connect(ps_db_url) as conn:
        row = conn.execute("SELECT count(*) FROM cars WHERE slug = 'gif'").fetchone()
        assert row == (0,)
    assert list(tmp_path.iterdir()) == []


def test_main_bucket_default_client(
    ps_db_url: str, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    import google.cloud.storage as gcs

    monkeypatch.chdir(tmp_path)
    _clear_store_env(monkeypatch)
    created: list[PsClient] = []

    class PsDefaultClient(PsClient):
        def __init__(self, *a: Any, **k: Any) -> None:
            super().__init__()
            created.append(self)

    monkeypatch.setattr(gcs, "Client", PsDefaultClient)
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-bucket",
            "bkt",
        ]
    )
    assert code == 0
    assert len(created) == 1
    objects = created[0].objects
    assert objects
    with psycopg.connect(ps_db_url) as conn:
        keys = {r[0] for r in conn.execute("SELECT photo_key FROM cars").fetchall()}
    assert keys
    assert {k for _, k in objects} == keys
    for (bucket, key), (data, _ctype) in objects.items():
        assert bucket == "bkt"
        assert hashlib.sha256(data).hexdigest() + ".png" == key
    assert list(tmp_path.iterdir()) == []


def ps_nolicence_record(slug: str, lic: Any) -> CarRecord:
    rec = ps_record(slug, "png")
    photo = replace(rec.photo, credit="Someone", license=lic)
    return replace(rec, photo=photo)


@pytest.mark.parametrize("lic", [None, ""])
def test_missing_licence_skipped_dir(lic: Any, tmp_path: Path) -> None:
    cat = PsCatalog()
    report = cli.run(
        PsProvider([ps_nolicence_record("nl", lic)]), cat, DirPhotoWriter(tmp_path)
    )
    assert report.skipped == 1
    assert (report.new, report.changed, report.unchanged) == (0, 0, 0)
    assert "nl" not in cat.rows
    assert list(tmp_path.iterdir()) == []


@pytest.mark.parametrize("lic", [None, ""])
def test_missing_licence_skipped_bucket(lic: Any) -> None:
    cat = PsCatalog()
    client = PsClient()
    good = ps_record("good", "png")
    report = cli.run(
        PsProvider([ps_nolicence_record("nl", lic), good]),
        cat,
        BucketPhotoWriter("bkt", client),
    )
    assert report.skipped == 1 and report.new == 1
    assert set(cat.rows) == {"good"}
    assert list(client.objects) == [("bkt", cat.rows["good"][1])]


@pytest.mark.parametrize("lic", [None, ""])
def test_missing_licence_skipped_db_exit0(
    lic: Any,
    ps_db_url: str,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _clear_store_env(monkeypatch)
    rec = ps_nolicence_record("nl", lic)
    monkeypatch.setattr(FixtureProvider, "cars", lambda self: [rec])
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-dir",
            str(tmp_path),
        ]
    )
    assert code == 0
    assert "skipped=1" in capsys.readouterr().out
    with psycopg.connect(ps_db_url) as conn:
        assert conn.execute("SELECT count(*) FROM cars").fetchone() == (0,)
    assert list(tmp_path.iterdir()) == []


def ps_nocredit_record(slug: str, credit: Any) -> CarRecord:
    rec = ps_record(slug, "png")
    photo = replace(rec.photo, credit=credit, license="CC BY 4.0")
    return replace(rec, photo=photo)


@pytest.mark.parametrize("credit", [None, ""])
def test_missing_credit_skipped_dir(credit: Any, tmp_path: Path) -> None:
    cat = PsCatalog()
    report = cli.run(
        PsProvider([ps_nocredit_record("nc", credit)]), cat, DirPhotoWriter(tmp_path)
    )
    assert report.skipped == 1
    assert (report.new, report.changed, report.unchanged) == (0, 0, 0)
    assert "nc" not in cat.rows
    assert list(tmp_path.iterdir()) == []


@pytest.mark.parametrize("credit", [None, ""])
def test_missing_credit_skipped_bucket(credit: Any) -> None:
    cat = PsCatalog()
    client = PsClient()
    good = ps_record("good", "png")
    report = cli.run(
        PsProvider([ps_nocredit_record("nc", credit), good]),
        cat,
        BucketPhotoWriter("bkt", client),
    )
    assert report.skipped == 1 and report.new == 1
    assert set(cat.rows) == {"good"}
    assert list(client.objects) == [("bkt", cat.rows["good"][1])]


@pytest.mark.parametrize("credit", [None, ""])
def test_missing_credit_skipped_db_exit0(
    credit: Any,
    ps_db_url: str,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _clear_store_env(monkeypatch)
    rec = ps_nocredit_record("nc", credit)
    monkeypatch.setattr(FixtureProvider, "cars", lambda self: [rec])
    code = cli.main(
        [
            "--provider",
            "fixture",
            "--database-url",
            ps_db_url,
            "--photo-dir",
            str(tmp_path),
        ]
    )
    assert code == 0
    assert "skipped=1" in capsys.readouterr().out
    with psycopg.connect(ps_db_url) as conn:
        assert conn.execute("SELECT count(*) FROM cars").fetchone() == (0,)
    assert list(tmp_path.iterdir()) == []


PS_RIFF_BAD = {
    "wav": b"RIFF" + b"\x10\x00\x00\x00" + b"WAVE" + b"wav-body-5",
    "avi": b"RIFF" + b"\x10\x00\x00\x00" + b"AVI " + b"avi-body-6",
    "no_riff": b"XXXX" + b"\x10\x00\x00\x00" + b"WEBP" + b"fake-body-7",
    "riff_lower": b"riff" + b"\x10\x00\x00\x00" + b"WEBP" + b"fake-body-8",
}


def test_image_ext_webp_needs_riff_and_webp() -> None:
    from dailydriver_populate.photos import image_ext

    assert image_ext(PS_BODIES["webp"]) == "webp"
    for body in PS_RIFF_BAD.values():
        assert image_ext(body) is None


def ps_riff_record(slug: str, kind: str) -> CarRecord:
    rec = ps_record(slug, "webp")
    photo = replace(rec.photo, data=PS_RIFF_BAD[kind], ext="webp")
    return replace(rec, photo=photo)


@pytest.mark.parametrize("kind", sorted(PS_RIFF_BAD))
def test_riff_not_webp_skipped(kind: str, tmp_path: Path) -> None:
    cat = PsCatalog()
    client = PsClient()
    good = ps_record("good", "webp")
    report = cli.run(
        PsProvider([ps_riff_record("bad", kind), good]),
        cat,
        BucketPhotoWriter("bkt", client),
    )
    assert report.skipped == 1 and report.new == 1
    assert set(cat.rows) == {"good"}
    assert list(client.objects) == [("bkt", cat.rows["good"][1])]
    cat2 = PsCatalog()
    r2 = cli.run(
        PsProvider([ps_riff_record("bad", kind)]), cat2, DirPhotoWriter(tmp_path)
    )
    assert r2.skipped == 1 and not cat2.rows
    assert list(tmp_path.iterdir()) == []
