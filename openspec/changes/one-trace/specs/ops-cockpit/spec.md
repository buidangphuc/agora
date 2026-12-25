## MODIFIED Requirements

### Requirement: Recent traces come from Jaeger

The gateway SHALL query the Jaeger query API server-side (`JAEGER_QUERY_URL`) with a
fixed query (service `gateway`, last 1 h, limit 5) and return each trace's id, root
operation, span count, duration and start time in `recent_traces`, linking each to the
Jaeger UI. It SHALL NOT accept a query from the browser. The root operation is the procedure or route of the
request that `gateway` served.

#### Scenario: A real request appears as a trace

- **WHEN** a request has passed through the gateway in the last hour and Jaeger is up
- **THEN** `recent_traces` contains at least one entry whose id opens in the Jaeger UI and whose operation is the procedure of that request
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitTracesFromJaeger`; `edge/gateway/internal/app/cockpit_jaeger_test.go` `TestServedRequestAppearsInRecentTraces`

#### Scenario: Jaeger unavailable

- **WHEN** `JAEGER_QUERY_URL` is unset or Jaeger is unreachable
- **THEN** `recent_traces` is empty and the HUD shows "Chưa có dữ liệu"
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitJaegerUnavailable`
