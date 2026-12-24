"""OpenTelemetry wiring of the app: HTTP server spans, off unless configured."""

import pytest

pytest.importorskip("opentelemetry.sdk")

from opentelemetry import trace
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import SimpleSpanProcessor
from opentelemetry.sdk.trace.export.in_memory_span_exporter import (
    InMemorySpanExporter,
)

from app.bootstrap.application import create_app
from tests.factories import (
    ECHO_PATH,
    add_echo_route,
    api_client_for,
    build_test_settings,
)

SECRET = "do-not-export-this-prompt"  # pragma: allowlist secret


def test_create_app_instruments_fastapi_only_when_enabled():
    off = create_app(settings=build_test_settings(), init_resources=False)
    on = create_app(
        settings=build_test_settings(OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:1"),
        init_resources=False,
    )
    try:
        assert getattr(off, "_is_instrumented_by_opentelemetry", False) is False
        assert on._is_instrumented_by_opentelemetry is True
    finally:
        FastAPIInstrumentor.uninstrument_app(on)


async def test_a_request_is_traced_without_its_content(monkeypatch):
    spans = InMemorySpanExporter()
    provider = TracerProvider()
    provider.add_span_processor(SimpleSpanProcessor(spans))
    monkeypatch.setattr(trace, "_TRACER_PROVIDER", provider)
    app = add_echo_route(
        create_app(
            settings=build_test_settings(
                OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:1"
            ),
            init_resources=False,
        )
    )
    monkeypatch.setattr("app.core.telemetry_otel.build_telemetry", _NoExport)
    monkeypatch.setattr("app.core.telemetry_otel.install_globals", lambda t: None)
    try:
        async with api_client_for(app) as client:
            response = await client.post(
                ECHO_PATH,
                headers={"Authorization": "Bearer test-token"},
                json={"message": SECRET},
            )
            await client.get("/healthz")
    finally:
        FastAPIInstrumentor.uninstrument_app(app)

    assert response.status_code == 200
    finished = spans.get_finished_spans()
    assert f"POST {ECHO_PATH}" in [span.name for span in finished]
    assert not [span.name for span in finished if "healthz" in span.name]
    assert SECRET not in "".join(span.to_json() for span in finished)


class _NoExport:
    def __init__(self, settings: object) -> None:
        pass

    def shutdown(self) -> None:
        pass
