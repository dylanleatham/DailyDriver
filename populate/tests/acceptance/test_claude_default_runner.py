from datetime import date

import pytest
from claude_fakes import fixed_clock

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider, ClaudeNotFoundError


def test_default_runner_raises_not_found_without_claude(monkeypatch, tmp_path):
    monkeypatch.setenv("PATH", str(tmp_path))
    provider = ClaudeCodeProvider(clock=fixed_clock(date(2027, 1, 15)))
    with pytest.raises(ClaudeNotFoundError):
        list(provider.cars())
