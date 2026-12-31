import subprocess
import sys
import time

import pytest

from dailydriver_populate.providers import claude_code


def test_run_command_returns_text_output_without_raising() -> None:
    argv = [
        sys.executable,
        "-c",
        'import sys; print("héllo"); sys.stderr.write("err"); sys.exit(3)',
    ]
    result = claude_code.run_command(argv, 20)
    assert isinstance(result, subprocess.CompletedProcess)
    assert result.returncode == 3
    assert isinstance(result.stdout, str)
    assert isinstance(result.stderr, str)
    assert result.stdout == "héllo\n"
    assert result.stderr == "err"


def test_run_command_enforces_timeout() -> None:
    argv = [sys.executable, "-c", "import time; time.sleep(30)"]
    start = time.monotonic()
    with pytest.raises(subprocess.TimeoutExpired):
        claude_code.run_command(argv, 0.5)
    elapsed = time.monotonic() - start
    assert elapsed < 10
