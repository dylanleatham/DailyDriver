from dailydriver_populate.providers import get_provider
from dailydriver_populate.providers.fixture import FixtureProvider


def _coupe_a_photo_field(field: str) -> str | None:
    cars = list(FixtureProvider().cars())
    matches = [c for c in cars if c.name == "Fixture Coupe A"]
    assert len(matches) == 1
    value: str | None = getattr(matches[0].photo, field)
    return value


def test_coupe_a_credit() -> None:
    assert _coupe_a_photo_field("credit") == "Test data, not a real credit"


def test_coupe_a_license() -> None:
    assert _coupe_a_photo_field("license") == "TEST-ONLY"


def test_every_car_has_credit_and_license() -> None:
    cars = list(get_provider("fixture").cars())
    assert len(cars) >= 3
    for car in cars:
        assert car.photo.credit
        assert car.photo.license
