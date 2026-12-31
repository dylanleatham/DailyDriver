import subprocess
from datetime import date
from typing import Any

from claude_fakes import FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


class _TimeoutRecorder(FakeClaude):
    def __init__(self, listings: dict[str, list[dict[str, Any]]]) -> None:
        super().__init__(listings)
        self.timeouts: list[float] = []

    def __call__(
        self, argv: list[str], timeout: float
    ) -> subprocess.CompletedProcess[str]:
        self.timeouts.append(timeout)
        return super().__call__(argv, timeout)


def test_timeout_300_every_call() -> None:
    fake = _TimeoutRecorder({"Chevrolet": [model("Corvette")]})
    list(ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars())
    assert len(fake.timeouts) == len(fake.calls) >= 2
    assert all(t == 300 for t in fake.timeouts)
