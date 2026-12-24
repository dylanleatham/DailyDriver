import pytest
from opentelemetry.sdk.trace.export import BatchSpanProcessor

from dailydriver_populate import telemetry


@pytest.fixture(autouse=True)
def no_endpoint(monkeypatch: pytest.MonkeyPatch) -> None:
    for name in (*telemetry.ENDPOINT_VARIABLES, "OTEL_SERVICE_NAME"):
        monkeypatch.delenv(name, raising=False)


def processors(provider: object) -> list[object]:
    multi = provider._active_span_processor  # type: ignore[attr-defined]
    return list(multi._span_processors)


def test_setup_without_endpoint_records_only() -> None:
    provider = telemetry.setup("test-service", "v1")
    attrs = provider.resource.attributes
    assert attrs["service.name"] == "test-service"
    assert attrs["service.version"] == "v1"
    assert processors(provider) == []
    with provider.get_tracer("test").start_as_current_span("work") as span:
        assert span.get_span_context().is_valid
    provider.shutdown()


def test_setup_with_endpoint_exports(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
    provider = telemetry.setup("test-service", "v1")
    assert [type(p) for p in processors(provider)] == [BatchSpanProcessor]


def test_service_name_from_environment(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("OTEL_SERVICE_NAME", "renamed")
    provider = telemetry.setup("test-service", "v1")
    assert provider.resource.attributes["service.name"] == "renamed"
