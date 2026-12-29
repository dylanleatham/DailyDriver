import pytest

from dailydriver_populate.providers import get_provider


def test_unknown_provider_message() -> None:
    with pytest.raises(ValueError) as exc:
        get_provider("no-such-provider")
    assert str(exc.value) == "unknown provider: no-such-provider"


def test_unknown_provider_names_requested() -> None:
    with pytest.raises(ValueError) as exc:
        get_provider("other")
    assert str(exc.value) == "unknown provider: other"
