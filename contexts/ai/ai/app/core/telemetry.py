"""The guard for the optional OpenTelemetry install (the ``otel`` extra)."""

import importlib

_HINT = "install the OTel extra: `uv sync --extra otel` (or `pip install '.[otel]'`)"


def require_otel() -> None:
    try:
        importlib.import_module("opentelemetry.sdk.trace")
    except ImportError as exc:
        raise RuntimeError(
            f"OpenTelemetry is required by OTEL_EXPORTER_OTLP_ENDPOINT — {_HINT}"
        ) from exc
