"""The service's HTTP API."""

import json
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from opentelemetry import propagate, trace
from opentelemetry.trace import SpanKind

Response = tuple[HTTPStatus, str, bytes]


def route(method: str, path: str, service: str, version: str) -> Response:
    """Answer one request: its status, content type and body."""
    if path in ("/healthz", "/readyz"):
        if method != "GET":
            return HTTPStatus.METHOD_NOT_ALLOWED, "text/plain", b""
        return HTTPStatus.OK, "text/plain; charset=utf-8", b"ok\n"
    if path == "/":
        if method != "GET":
            return HTTPStatus.METHOD_NOT_ALLOWED, "text/plain", b""
        body = json.dumps({"service": service, "version": version})
        return HTTPStatus.OK, "application/json", body.encode() + b"\n"
    return HTTPStatus.NOT_FOUND, "text/plain; charset=utf-8", b"not found\n"


def make_server(
    host: str, port: int, service: str, version: str
) -> ThreadingHTTPServer:
    """Return an HTTP server for the API, not yet serving.

    Every request gets a span, joined to the caller's trace when the request
    carries one.
    """
    tracer = trace.get_tracer(__name__)

    class Handler(BaseHTTPRequestHandler):
        def handle_one(self, method: str) -> None:
            path = self.path.split("?", 1)[0]
            context = propagate.extract(dict(self.headers))
            with tracer.start_as_current_span(
                f"{method} {path}", context=context, kind=SpanKind.SERVER
            ) as span:
                status, content_type, body = route(method, path, service, version)
                span.set_attribute("http.request.method", method)
                span.set_attribute("url.path", path)
                span.set_attribute("http.response.status_code", int(status))
                self.send_response(status)
                self.send_header("Content-Type", content_type)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        def do_GET(self) -> None:
            self.handle_one("GET")

        def do_POST(self) -> None:
            self.handle_one("POST")

    return ThreadingHTTPServer((host, port), Handler)
