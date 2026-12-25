# Observability

Optional OpenTelemetry export of HTTP and gRPC traces and metrics over OTLP/HTTP. Off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set; when off, nothing is imported or built.

Separately from OTel, `GET /metrics` always serves Prometheus text: `ai_grpc_requests_total` (gRPC requests handled by this process; KEDA scales ai on its rate), `chat_unverified_claim_total`, and the assistant series `eval_assistant_replies_total`, `eval_guard_decisions_total`, `eval_guard_skipped_total`, `eval_guard_duration_seconds` and `eval_guard_regenerate_duration_seconds` (each appears after its first event).

## Enable

1. Install the extra: `uv sync --extra otel` (or `pip install '.[otel]'`). Without it the app runs normally; a set endpoint then fails at startup naming the extra.
2. Set the settings:

| Setting | Default | Meaning |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | Base OTLP/HTTP URL, e.g. `http://localhost:4318` (the app appends `/v1/traces` and `/v1/metrics`). Setting it turns on tracing and metrics. |
| `OTEL_SERVICE_NAME` | `ai-platform` | `service.name` resource attribute. |
| `OTEL_TRACES_SAMPLE_RATIO` | `1.0` | Head sampling ratio in `[0, 1]`, parent-based. |

## What is emitted

- FastAPI auto-instrumentation (HTTP server spans and metrics; `healthz` and `readyz` excluded).
- One server span per gRPC call, in the trace of the caller (`traceparent` metadata), with the request id; health and reflection calls have none.
- Never request or response bodies, and never a user id.

Langfuse (`LANGFUSE_*`, on when both keys are set) is a separate, independent tracing integration for LLM calls.

## Local collector

`otel-collector.debug.yaml` runs the OpenTelemetry Collector with the debug exporter so you can see what the app emits without choosing a backend:

```bash
docker run --rm -p 4318:4318 \
  -v "$PWD/ops/observability/otel-collector.debug.yaml:/etc/otelcol/config.yaml" \
  otel/opentelemetry-collector:latest --config /etc/otelcol/config.yaml
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 uv run uvicorn main:app
```

Route to a real backend by changing the collector's exporters, not the app.

## Not covered

Trace context on the calls `ai` makes to `search` and `listing`, and prompt/output capture.
