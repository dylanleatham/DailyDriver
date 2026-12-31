"""The populate command line."""

import argparse
import os
import sys
from dataclasses import dataclass, field
from pathlib import Path

from dailydriver_populate.catalog import Catalog, PostgresCatalog
from dailydriver_populate.photos import DirPhotoWriter, PhotoWriter, photo_key
from dailydriver_populate.providers import Provider, get_provider
from dailydriver_populate.validate import missing_fields


@dataclass
class Report:
    new: int = 0
    changed: int = 0
    unchanged: int = 0
    skipped: int = 0
    lines: list[str] = field(default_factory=list)

    def totals(self) -> str:
        return (
            f"populate: new={self.new} changed={self.changed} "
            f"unchanged={self.unchanged} skipped={self.skipped}"
        )


def run(provider: Provider, catalog: Catalog, photos: PhotoWriter) -> Report:
    """Validate each record, write its photo, then upsert the car."""
    report = Report()
    for record in provider.cars():
        missing = missing_fields(record)
        if missing:
            report.skipped += 1
            report.lines.append(
                f"populate: skipped {record.brand} {record.name}: "
                f"missing {', '.join(missing)}"
            )
            continue
        assert record.photo is not None
        key = photo_key(record)
        photos.put(key, record.photo.data)
        outcome = catalog.upsert(record, key)
        setattr(report, outcome, getattr(report, outcome) + 1)
        if outcome != "unchanged":
            report.lines.append(f"populate: {outcome} {record.brand} {record.name}")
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
    for line in report.lines:
        print(line)
    print(report.totals())
    return 0
