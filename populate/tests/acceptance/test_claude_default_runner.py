from datetime import date
from pathlib import Path

import pytest
from claude_fakes import fixed_clock

from dailydriver_populate.providers.claude_code import (
    ClaudeCodeProvider,
    ClaudeNotFoundError,
)


def test_default_runner_raises_not_found_without_claude(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    monkeypatch.setenv("PATH", str(tmp_path))
    provider = ClaudeCodeProvider(clock=fixed_clock(date(2027, 1, 15)))
    with pytest.raises(ClaudeNotFoundError):
        list(provider.cars())
