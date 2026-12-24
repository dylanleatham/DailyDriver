"""Run the service: python -m dailydriver_populate.

It listens on PORT (default 8080) and stops gracefully on SIGTERM or an
interrupt.
"""

import logging
import os
import signal
import sys
import threading
from http.server import ThreadingHTTPServer
from types import FrameType

from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider

from dailydriver_populate import (
    SERVICE,
    __version__,
    server,
    telemetry,
)

log = logging.getLogger(__name__)


def serve(httpd: ThreadingHTTPServer, provider: TracerProvider) -> None:
    """Serve until httpd.shutdown() is called, then flush the traces."""
    host, port = httpd.server_address[:2]
    log.info("listening on %s:%s, version %s", host, port, __version__)
    try:
        httpd.serve_forever()
    finally:
        httpd.server_close()
        provider.shutdown()


def main() -> int:
    """Start the service and serve until it is told to stop."""
    logging.basicConfig(level=logging.INFO)
    provider = telemetry.setup(SERVICE, __version__)
    trace.set_tracer_provider(provider)
    port = int(os.environ.get("PORT", "8080"))
    httpd = server.make_server("", port, SERVICE, __version__)

    def stop(signum: int, _frame: FrameType | None) -> None:
        # shutdown() waits for serve_forever() to return, so it can't run on
        # the thread that serves.
        threading.Thread(target=httpd.shutdown).start()

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    serve(httpd, provider)
    return 0


if __name__ == "__main__":
    sys.exit(main())
