## Why

Only the upstream client of `gateway` creates spans, so a request with two upstream calls gives two traces, and the AI service is in none. A slow answer
of the assistant cannot be followed through both services.

## What Changes

- `gateway` starts one server span per request, always as a new trace, with the request id on it.
- `ai` starts a server span per RPC in the trace of its caller when its telemetry endpoint is set.
- Compose builds `ai` with the `otel` extra and takes the endpoint from `AI_OTEL_EXPORTER_OTLP_ENDPOINT`, empty by default.
- The trace list of the cockpit shows the procedure or route as the operation.

## Capabilities

### Modified Capabilities
- `observability`, `ops-cockpit`

## Impact

`edge/gateway/internal/edge`, `contexts/ai/ai`, `infra/compose/services.yaml`. No contract, event or database change.

## Non-goals

- No tracing in the browser or in the web servers.
- `ai` does not pass the trace on to `search` and `listing`.

## Non-functional requirements

- With telemetry off, `gateway` uses the no-op tracer and `ai` loads no OpenTelemetry module.
- Setting the endpoint of `ai` also turns on its metrics export.

## Data classification

A span holds the procedure or route, the request id and the result. It holds no user id, no path parameter, no query and no message text.

## Threat model

- A client cannot join or name a trace: `gateway` ignores `traceparent`.
- `ai` accepts `traceparent` only from the services that can reach its gRPC port.
