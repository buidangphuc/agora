"""OpenTelemetry-backed telemetry (optional ``otel`` extra).

Imported lazily, only after ``require_otel()`` passed.
"""

from __future__ import annotations

from collections.abc import Callable, Mapping

from fastapi import FastAPI
from opentelemetry.context import attach, detach
from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.metrics import set_meter_provider
from opentelemetry.sdk.metrics import MeterProvider
from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
from opentelemetry.sdk.resources import SERVICE_NAME, Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.trace.sampling import ParentBased, TraceIdRatioBased
from opentelemetry.trace import (
    SpanKind,
    Status,
    StatusCode,
    get_tracer,
    set_span_in_context,
    set_tracer_provider,
)
from opentelemetry.trace.propagation.tracecontext import (
    TraceContextTextMapPropagator,
)

from app.core.config import Settings

_HEALTH_PATHS = "healthz,readyz"


class Telemetry:
    """Typed handle over the providers."""

    def __init__(
        self,
        *,
        tracer_provider: TracerProvider,
        meter_provider: MeterProvider,
    ) -> None:
        self.tracer_provider = tracer_provider
        self.meter_provider = meter_provider

    def shutdown(self) -> None:
        self.tracer_provider.shutdown()
        self.meter_provider.shutdown()


def build_telemetry(settings: Settings) -> Telemetry:
    resource = Resource.create({SERVICE_NAME: settings.OTEL_SERVICE_NAME})
    base = settings.OTEL_EXPORTER_OTLP_ENDPOINT.rstrip("/")
    tracer_provider = TracerProvider(
        resource=resource,
        sampler=ParentBased(TraceIdRatioBased(settings.OTEL_TRACES_SAMPLE_RATIO)),
    )
    tracer_provider.add_span_processor(
        BatchSpanProcessor(OTLPSpanExporter(endpoint=f"{base}/v1/traces"))
    )
    meter_provider = MeterProvider(
        resource=resource,
        metric_readers=[
            PeriodicExportingMetricReader(
                OTLPMetricExporter(endpoint=f"{base}/v1/metrics")
            )
        ],
    )
    return Telemetry(
        tracer_provider=tracer_provider,
        meter_provider=meter_provider,
    )


def install_globals(telemetry: Telemetry) -> None:
    """Point the FastAPI instrumentation (global API) at these providers."""
    set_tracer_provider(telemetry.tracer_provider)
    set_meter_provider(telemetry.meter_provider)


def start_rpc_span(
    method: str, metadata: Mapping[str, str], request_id: str
) -> Callable[[str | None], None]:
    """Start a server span in the caller's trace; the result ends it."""
    span = get_tracer(__name__).start_span(
        method,
        context=TraceContextTextMapPropagator().extract(metadata),
        kind=SpanKind.SERVER,
        attributes={"request_id": request_id},
    )
    token = attach(set_span_in_context(span))

    def end(server_error: str | None) -> None:
        detach(token)
        if server_error is not None:
            span.set_status(Status(StatusCode.ERROR, server_error))
        span.end()

    return end


def instrument_fastapi(app: FastAPI) -> None:
    FastAPIInstrumentor.instrument_app(app, excluded_urls=_HEALTH_PATHS)
