"""OpenTelemetry tracing setup for the service."""

import os

from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor

# Either variable names an OTLP endpoint, as the OpenTelemetry specification
# defines them.
ENDPOINT_VARIABLES = (
    "OTEL_EXPORTER_OTLP_ENDPOINT",
    "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
)


def setup(service: str, version: str) -> TracerProvider:
    """Return a tracer provider for the service.

    Spans are exported over OTLP/HTTP when an endpoint is set with
    OTEL_EXPORTER_OTLP_ENDPOINT or OTEL_EXPORTER_OTLP_TRACES_ENDPOINT; without
    one they are recorded but go nowhere. OTEL_SERVICE_NAME and
    OTEL_RESOURCE_ATTRIBUTES add to or override the resource set here.
    """
    attributes = {"service.version": version}
    if not os.environ.get("OTEL_SERVICE_NAME"):
        attributes["service.name"] = service
    provider = TracerProvider(resource=Resource.create(attributes))
    if any(os.environ.get(name) for name in ENDPOINT_VARIABLES):
        provider.add_span_processor(BatchSpanProcessor(OTLPSpanExporter()))
    return provider
