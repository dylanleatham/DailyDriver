import subprocess
from datetime import date

import pytest
from claude_fakes import FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import (
    ClaudeCodeProvider,
    ClaudeNotFoundError,
)

MESSAGE = "claude command not found: install Claude Code and sign in"


def _missing(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
    raise FileNotFoundError(2, "No such file or directory", "claude")


def test_not_found_message_exact_on_listing() -> None:
    provider = ClaudeCodeProvider(runner=_missing, clock=fixed_clock(date(2027, 1, 15)))
    with pytest.raises(ClaudeNotFoundError) as excinfo:
        list(provider.cars())
    assert str(excinfo.value) == MESSAGE
    assert excinfo.value.args == (MESSAGE,)


def test_not_found_message_exact_on_detail() -> None:
    fake = FakeClaude(listings={"Buick": [model("Regal")]})

    def runner(argv: list[str], timeout: float) -> subprocess.CompletedProcess[str]:
        if "Regal" in argv[2]:
            raise FileNotFoundError("claude")
        return fake(argv, timeout)

    provider = ClaudeCodeProvider(runner=runner, clock=fixed_clock(date(2027, 1, 15)))
    with pytest.raises(ClaudeNotFoundError) as excinfo:
        list(provider.cars())
    assert str(excinfo.value) == MESSAGE


def test_not_found_is_an_exception_with_no_stderr_warning(
    capsys: pytest.CaptureFixture[str],
) -> None:
    provider = ClaudeCodeProvider(runner=_missing, clock=fixed_clock(date(2027, 1, 15)))
    with pytest.raises(Exception) as excinfo:
        list(provider.cars())
    assert type(excinfo.value) is ClaudeNotFoundError
    assert capsys.readouterr().err == ""
