"""Validation of car records before they are written."""

from dailydriver_populate.providers import CarResearch


def missing_fields(record: CarResearch) -> list[str]:
    """Return the required fields the record lacks, in a fixed order."""
    missing = []
    if record.photo is None or len(record.photo.data) == 0:
        missing.append("photo")
    if record.year_introduced is None:
        missing.append("year introduced")
    if record.summary.strip() == "":
        missing.append("summary")
    return missing
