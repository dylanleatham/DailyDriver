from claude_fakes import FakeClaude, model

from dailydriver_populate.providers import PhotoFile
from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_photo_for_result_attached_with_brand_and_name() -> None:
    photo = PhotoFile(
        data=b"img", ext="jpg", source_url=None, credit=None, license=None
    )
    calls: list[tuple[str, str]] = []

    def photo_for(brand: str, name: str) -> PhotoFile:
        calls.append((brand, name))
        return photo

    fake = FakeClaude({"Chevrolet": [model("Corvette")]})
    cars = list(ClaudeCodeProvider(runner=fake, photo_for=photo_for).cars())
    assert len(cars) == 1
    assert cars[0].photo == photo
    assert calls == [("Chevrolet", "Corvette")]
