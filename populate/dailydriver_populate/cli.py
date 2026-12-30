"""The populate command line."""

import argparse
import os
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import httpx

from dailydriver_populate.catalog import Catalog, PostgresCatalog
from dailydriver_populate.photos import (
    BucketPhotoWriter,
    DirPhotoWriter,
    PhotoWriter,
    image_ext,
    photo_key,
)
from dailydriver_populate.providers import Provider, get_provider


@dataclass
class Report:
    new: int = 0
    changed: int = 0
    unchanged: int = 0
    skipped: int = 0


def run(provider: Provider, catalog: Catalog, photos: PhotoWriter) -> Report:
    """Write each record's photo, then upsert the car."""
    report = Report()
    for record in provider.cars():
        if (
            not record.summary
            or record.year_introduced is None
            or not record.photo.data
            or image_ext(record.photo.data) is None
            or not (record.photo.credit or "").strip()
            or not (record.photo.license or "").strip()
        ):
            report.skipped += 1
            continue
        key = photo_key(record)
        photos.put(key, record.photo.data)
        outcome = catalog.upsert(record, key)
        setattr(report, outcome, getattr(report, outcome) + 1)
    return report


def main(
    argv: list[str] | None = None,
    *,
    transport: httpx.BaseTransport | None = None,
    storage_client: Any = None,
) -> int:
    parser = argparse.ArgumentParser(prog="dailydriver_populate")
    parser.add_argument("--provider", required=True, choices=["fixture"])
    parser.add_argument("--database-url", default=os.environ.get("DATABASE_URL"))
    parser.add_argument("--photo-dir", default=os.environ.get("PHOTO_DIR"))
    parser.add_argument("--photo-bucket", default=os.environ.get("PHOTO_BUCKET"))
    args = parser.parse_args(argv)
    if not args.database_url:
        parser.error("--database-url or DATABASE_URL is required")
    if not args.photo_dir and not args.photo_bucket:
        parser.error(
            "--photo-dir or PHOTO_DIR is required, or --photo-bucket or PHOTO_BUCKET"
        )
    if args.photo_dir and args.photo_bucket:
        parser.error(
            "use only one of --photo-dir (PHOTO_DIR) and --photo-bucket (PHOTO_BUCKET)"
        )
    try:
        provider = get_provider(args.provider)
        writer: PhotoWriter
        if args.photo_bucket:
            client = storage_client
            if client is None:
                from google.cloud import storage  # type: ignore[import-untyped]

                client = storage.Client()
            writer = BucketPhotoWriter(args.photo_bucket, client)
        else:
            writer = DirPhotoWriter(Path(args.photo_dir))
        with PostgresCatalog(args.database_url) as catalog:
            report = run(provider, catalog, writer)
    except Exception as exc:
        print(f"populate: error: {exc}", file=sys.stderr)
        return 1
    print(
        f"populate: new={report.new} changed={report.changed} "
        f"unchanged={report.unchanged} skipped={report.skipped}"
    )
    return 0
