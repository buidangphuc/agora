"""Server spans of the gRPC surface: in the caller's trace, off without an endpoint."""

import sys

import pytest

pytest.importorskip("opentelemetry.sdk")

from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import SimpleSpanProcessor
from opentelemetry.sdk.trace.export.in_memory_span_exporter import (
    InMemorySpanExporter,
)
from opentelemetry.trace import SpanKind

from app.bootstrap.grpc import rpc_span_starter
from app.transport.grpc.interceptors.tracing import TracingInterceptor
from tests.factories import build_test_settings
from tests.unit.transport.test_grpc_interceptors import HEALTH, STREAM, _call, _serve

TRACE_ID = "0af7651916cd43dd8448eb211c80319c"
CALLER = (
    ("traceparent", f"00-{TRACE_ID}-b7ad6b7169203331-01"),
    ("x-request-id", "req-7"),
    ("x-principal-id", "raw-user-7"),
)


@pytest.fixture
def spans(monkeypatch: pytest.MonkeyPatch) -> InMemorySpanExporter:
    exporter = InMemorySpanExporter()
    provider = TracerProvider()
    provider.add_span_processor(SimpleSpanProcessor(exporter))
    monkeypatch.setattr(trace, "_TRACER_PROVIDER", provider)
    return exporter


async def test_rpc_spans_join_the_trace_of_the_caller(spans: InMemorySpanExporter):
    starter = rpc_span_starter(
        build_test_settings(OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:1")
    )
    async with _serve(TracingInterceptor(starter)) as channel:
        await _call(channel, CALLER)
        async for _ in channel.unary_stream(STREAM)(b"", metadata=CALLER):
            pass
        await channel.unary_unary(HEALTH)(b"", metadata=CALLER)

    finished = spans.get_finished_spans()
    assert [s.name for s in finished] == ["t.Svc/Echo", "t.Svc/Stream"]
    assert {f"{s.context.trace_id:032x}" for s in finished} == {TRACE_ID}
    assert {s.kind for s in finished} == {SpanKind.SERVER}
    assert {s.attributes["request_id"] for s in finished} == {"req-7"}
    assert "raw-user-7" not in "".join(s.to_json() for s in finished)


def test_without_an_endpoint_no_telemetry_module_is_loaded(
    monkeypatch: pytest.MonkeyPatch,
):
    monkeypatch.setitem(sys.modules, "app.core.telemetry_otel", None)

    assert rpc_span_starter(build_test_settings()) is None
