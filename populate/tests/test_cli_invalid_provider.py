import socket
from pathlib import Path
from typing import Any

import pytest

from dailydriver_populate import cli


def test_invalid_provider_exits_two(
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    tmp_path: Path,
) -> None:
    connects: list[Any] = []

    def record(*args: Any, **kwargs: Any) -> None:
        connects.append(args)
        raise AssertionError("a connection was opened")

    monkeypatch.setattr(socket.socket, "connect", record)
    monkeypatch.setattr(socket, "create_connection", record)
    photo_dir = tmp_path / "photos"

    with pytest.raises(SystemExit) as excinfo:
        cli.main(
            [
                "--provider",
                "no-such-provider",
                "--database-url",
                "postgresql://u:p@127.0.0.1:1/db",
                "--photo-dir",
                str(photo_dir),
            ]
        )

    assert excinfo.value.code == 2
    captured = capsys.readouterr()
    assert "invalid choice" in captured.err
    assert "no-such-provider" in captured.err
    assert captured.out == ""
    assert connects == []
    assert not photo_dir.exists()
