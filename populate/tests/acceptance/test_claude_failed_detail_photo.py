import subprocess
from datetime import date

from claude_fakes import FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def _placeholder(detail):
    fake = FakeClaude({"Buick": [model("Regal")]}, {("Buick", "Regal"): detail})
    cars = list(ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars())
    assert len(cars) == 1
    return cars[0]


def test_failed_detail_photo_ext_and_data() -> None:
    c = _placeholder(subprocess.CompletedProcess(["claude"], 1, "", "boom"))
    assert c.photo is not None
    assert c.photo.data == b""
    assert isinstance(c.photo.data, bytes)
    assert c.photo.ext == "jpg"


def test_failed_detail_photo_for_unparseable_output() -> None:
    c = _placeholder("not json at all")
    assert c.photo is not None
    assert c.photo.data == b""
    assert c.photo.ext == "jpg"


def test_failed_detail_photo_for_timeout() -> None:
    def runner(argv, timeout):
        if "Regal" in argv[2]:
            raise subprocess.TimeoutExpired(argv, timeout)
        return FakeClaude({"Buick": [model("Regal")]})(argv, timeout)

    cars = list(ClaudeCodeProvider(runner=runner, clock=fixed_clock(date(2027, 1, 15))).cars())
    assert len(cars) == 1
    assert cars[0].photo is not None
    assert cars[0].photo.data == b""
    assert cars[0].photo.ext == "jpg"
