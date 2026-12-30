"""The populate command line."""

import argparse
import os
import sys
from dataclasses import dataclass
from pathlib import Path

from dailydriver_populate.catalog import Catalog, PostgresCatalog
from dailydriver_populate.photos import DirPhotoWriter, photo_key
from dailydriver_populate.providers import Provider, get_provider


@dataclass
class Report:
    new: int = 0
    changed: int = 0
    unchanged: int = 0
    skipped: int = 0


def run(provider: Provider, catalog: Catalog, photos: DirPhotoWriter) -> Report:
    """Write each record's photo, then upsert the car."""
    report = Report()
    for record in provider.cars():
        if (
            not record.summary
            or record.year_introduced is None
            or not record.photo.data
        ):
            report.skipped += 1
            continue
        key = photo_key(record)
        photos.put(key, record.photo.data)
        outcome = catalog.upsert(record, key)
        setattr(report, outcome, getattr(report, outcome) + 1)
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="dailydriver_populate")
    parser.add_argument("--provider", required=True, choices=["fixture"])
    parser.add_argument("--database-url", default=os.environ.get("DATABASE_URL"))
    parser.add_argument("--photo-dir", default=os.environ.get("PHOTO_DIR"))
    args = parser.parse_args(argv)
    if not args.database_url:
        parser.error("--database-url or DATABASE_URL is required")
    if not args.photo_dir:
        parser.error("--photo-dir or PHOTO_DIR is required")
    try:
        provider = get_provider(args.provider)
        with PostgresCatalog(args.database_url) as catalog:
            report = run(provider, catalog, DirPhotoWriter(Path(args.photo_dir)))
    except Exception as exc:
        print(f"populate: error: {exc}", file=sys.stderr)
        return 1
    print(
        f"populate: new={report.new} changed={report.changed} "
        f"unchanged={report.unchanged} skipped={report.skipped}"
    )
    return 0
