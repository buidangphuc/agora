## REMOVED Requirements

### Requirement: Tracing is unchanged

**Reason**: tracing changes now: a trace starts at the request that `gateway` serves.
**Migration**: "One trace covers a request from the gateway to the AI service" states the span behaviour. The export path to the collector and Jaeger stays.

## ADDED Requirements

### Requirement: One trace covers a request from the gateway to the AI service

With `OTEL_ENABLED=true`, `gateway` SHALL start one server span per request and SHALL start a new trace for it; it SHALL never adopt a trace id from a
client. The span SHALL be named by the procedure or the route, never by the raw path, and SHALL hold the request id. Every upstream call of the request
SHALL be in that trace. The live event stream `/api/events/live` SHALL have no server span, because it stays open for hours; `StreamChat` SHALL have one
that ends with the stream. When `ai` has a telemetry endpoint, it SHALL start a server span per RPC in the trace of its caller, except for health and
reflection calls; without the endpoint it SHALL load and export nothing. No span and no log line SHALL hold a raw user id.

#### Scenario: Two upstream calls of one request share one trace
- **WHEN** one `SearchListings` request needs two upstream calls
- **THEN** one server span named `platform.search.v1.SearchService/SearchListings` holds the request id, and both upstream spans are in its trace
- **VERIFIED BY**: `edge/gateway/internal/edge/tracing_test.go` `TestOneRequestWithTwoUpstreamCallsIsOneTrace`

#### Scenario: A client cannot choose the trace id
- **WHEN** a client sends a `traceparent` header
- **THEN** the server span has another trace id and no parent
- **VERIFIED BY**: `edge/gateway/internal/edge/tracing_test.go` `TestClientTraceparentIsNotAdopted`

#### Scenario: The live event stream has no server span and a chat stream has one
- **WHEN** a client opens and closes a live room and finishes one `StreamChat`
- **THEN** no span is exported for the live room, and one span is exported for `StreamChat` after the stream ends
- **VERIFIED BY**: `edge/gateway/internal/edge/tracing_test.go` `TestLiveRoomHasNoSpanAndAChatStreamHasOne`

#### Scenario: No raw user id in spans or logs
- **WHEN** a signed-in user with the id `raw-user-7` makes a request
- **THEN** no exported span and no log line holds `raw-user-7`
- **VERIFIED BY**: `edge/gateway/internal/edge/tracing_test.go` `TestSpansAndLogsHoldNoRawUserID`

#### Scenario: The AI service joins the trace of its caller
- **WHEN** a unary and a streaming call reach `ai` with a `traceparent`
- **THEN** each has one server span with the trace id of the caller and the request id, and a health call has none
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_grpc_tracing.py` `test_rpc_spans_join_the_trace_of_the_caller`

#### Scenario: Telemetry of the AI service is off without an endpoint
- **WHEN** `ai` starts without `OTEL_EXPORTER_OTLP_ENDPOINT`
- **THEN** its gRPC server loads no OpenTelemetry module and starts no span
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_grpc_tracing.py` `test_without_an_endpoint_no_telemetry_module_is_loaded`

#### Scenario: The local stack can export the spans of the AI service
- **WHEN** the compose file is read
- **THEN** the image of `ai` holds the `otel` extra, and its endpoint is empty unless `AI_OTEL_EXPORTER_OTLP_ENDPOINT` is set
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_ai_can_export_spans_and_does_not_by_default`
