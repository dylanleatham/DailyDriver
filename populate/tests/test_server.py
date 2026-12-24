import json
import threading
import urllib.error
import urllib.request
from collections.abc import Iterator
from http import HTTPStatus

import pytest

from dailydriver_populate import server


@pytest.mark.parametrize(
    ("method", "path", "status", "body"),
    [
        ("GET", "/healthz", HTTPStatus.OK, b"ok\n"),
        ("GET", "/readyz", HTTPStatus.OK, b"ok\n"),
        ("POST", "/healthz", HTTPStatus.METHOD_NOT_ALLOWED, b""),
        ("POST", "/", HTTPStatus.METHOD_NOT_ALLOWED, b""),
        ("GET", "/missing", HTTPStatus.NOT_FOUND, b"not found\n"),
    ],
)
def test_route(method: str, path: str, status: HTTPStatus, body: bytes) -> None:
    got_status, _, got_body = server.route(method, path, "test-service", "v1")
    assert (got_status, got_body) == (status, body)


def test_route_info() -> None:
    status, content_type, body = server.route("GET", "/", "test-service", "v1")
    assert status == HTTPStatus.OK
    assert content_type == "application/json"
    assert json.loads(body) == {"service": "test-service", "version": "v1"}


@pytest.fixture
def base_url() -> Iterator[str]:
    httpd = server.make_server("127.0.0.1", 0, "test-service", "v1")
    thread = threading.Thread(target=httpd.serve_forever)
    thread.start()
    host, port = httpd.server_address[:2]
    yield f"http://{host!s}:{port}"
    httpd.shutdown()
    thread.join()
    httpd.server_close()


def test_server_answers(base_url: str) -> None:
    with urllib.request.urlopen(f"{base_url}/healthz?probe=1") as resp:
        assert resp.status == HTTPStatus.OK
        assert resp.read() == b"ok\n"


def test_server_rejects_post(base_url: str) -> None:
    req = urllib.request.Request(f"{base_url}/", data=b"{}", method="POST")
    with pytest.raises(urllib.error.HTTPError) as err:
        urllib.request.urlopen(req)
    assert err.value.code == HTTPStatus.METHOD_NOT_ALLOWED
