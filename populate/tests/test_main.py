import threading
import urllib.request
from http import HTTPStatus

from opentelemetry.sdk.trace import TracerProvider

from dailydriver_populate import server
from dailydriver_populate.__main__ import serve


def test_serve_until_shutdown() -> None:
    httpd = server.make_server("127.0.0.1", 0, "test-service", "v1")
    thread = threading.Thread(target=serve, args=(httpd, TracerProvider()))
    thread.start()
    host, port = httpd.server_address[:2]
    with urllib.request.urlopen(f"http://{host!s}:{port}/readyz") as resp:
        assert resp.status == HTTPStatus.OK
    httpd.shutdown()
    thread.join(timeout=10)
    assert not thread.is_alive()
