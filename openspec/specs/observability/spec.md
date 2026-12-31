# observability Specification

## Purpose
Defines the platform's request metrics and tracing: the gateway emits real per-service metrics through OpenTelemetry, Prometheus scrapes them, and tracing keeps working as before.

## Requirements

### Requirement: The gateway emits real per-service request metrics via OpenTelemetry

The gateway SHALL emit OpenTelemetry RED metrics (request count and request
duration histograms) for every upstream service it calls, labelled by upstream
service, using a `MeterProvider` wired the same config-swappable, OFF-by-default
way as the existing tracer (ADR-0004). The metrics SHALL be exported over OTLP to
the otel-collector and require no per-service `promhttp` `/metrics` endpoint on the
other services. When observability is disabled (`OTEL_ENABLED=false`) the meter
SHALL be a no-op and add no runtime cost.

#### Scenario: Driving traffic through the gateway produces per-service metrics

- **WHEN** requests are routed through the gateway to upstream services (e.g.
  search and listing reads) with `OTEL_ENABLED=true`
- **THEN** the gateway emits request-count and duration-histogram metrics tagged
  with each upstream service, exported over OTLP to the otel-collector

#### Scenario: Metrics are disabled by default in local dev

- **WHEN** the gateway starts with `OTEL_ENABLED=false`
- **THEN** the meter provider is a no-op, no metrics are exported, and startup and
  request handling are unaffected

### Requirement: Prometheus scrapes real service metrics

Prometheus SHALL scrape real service request metrics so that per-service RPS,
latency and error-rate can be queried. In compose, Prometheus SHALL obtain the
gateway RED series from the otel-collector Prometheus exporter (`:8889`) and SHALL
additionally scrape `ai`'s existing Prometheus-text `/metrics`. In-cluster,
the Prometheus scrape config SHALL include the otel-collector exporter in addition
to the existing `ai` target.

#### Scenario: Prometheus exposes queryable service RPS after traffic

- **WHEN** traffic has been driven through the gateway and Prometheus has scraped
  at least one interval
- **THEN** a PromQL query for per-service request rate over the gateway RED series
  returns non-zero samples for the exercised services

#### Scenario: ai metrics remain scraped

- **WHEN** the compose and in-cluster Prometheus configs are applied
- **THEN** `ai`'s `/metrics` endpoint is a configured scrape target in both,
  and its request counter is queryable

### Requirement: Population Stability Index Calculation
The system MUST calculate PSI for numerical and categorical feature distributions between a baseline dataset and a target dataset.

#### Scenario: Identical distributions have zero drift
- **GIVEN** a baseline feature sample and an identical target feature sample
- **WHEN** PSI is computed
- **THEN** the PSI score is approximately 0.0 and drift status is NO_DRIFT.
- **VERIFIED BY**: contexts/ai/recsys/tests/test_drift.py › test_identical_distributions_have_zero_drift. Not verifiable end to end: PSI is arithmetic over two in-memory samples; no deployed surface takes a baseline and a target sample.

#### Scenario: Shifted distribution triggers significant drift alert
- **GIVEN** a baseline distribution centered at one range and a target distribution shifted significantly
- **WHEN** PSI is computed
- **THEN** the PSI score exceeds 0.25 and drift status is SIGNIFICANT_DRIFT.
- **VERIFIED BY**: contexts/ai/recsys/tests/test_drift.py › test_shifted_distribution_triggers_significant_drift. Not verifiable end to end: PSI is arithmetic over two in-memory samples; no deployed surface takes a baseline and a target sample.

### Requirement: Multi-Feature Drift Report
The system MUST generate a comprehensive drift assessment across multiple features, reporting individual PSI metrics and an overall model drift flag.

#### Scenario: Multi-feature dataset drift evaluation
- **GIVEN** a dictionary of baseline and target feature columns
- **WHEN** drift evaluation is run
- **THEN** a structured report containing per-feature PSI, drift levels, and whether any feature exceeds the alert threshold is produced.
- **VERIFIED BY**: contexts/ai/recsys/tests/test_drift.py › test_drift_detector_multi_feature_and_prometheus. Not verifiable end to end: the report is a library return value; its deployed form is the per-run record covered by the scenarios below.

### Requirement: Each run is compared with the generation it replaces
Every recsys run SHALL summarise its training distribution (the dataset's pair weights, items per user, users per item)
and its predictions (each user's best recommendation score) and store that summary as the JSON artifact `drift_sketches.json` of its MLflow run. It SHALL
compute the PSI of those features against the `drift_sketches.json` of the run behind the `champion` version of `recsys-als`, which is the generation the run
would replace, and record the verdict as params of its MLflow run (`drift.*`, with the baseline version, the
alert threshold, per-feature PSI and level, and an overall flag; the largest PSI as the metric `drift_psi_max`) and in the
run summary. A feature is flagged when its PSI reaches `DRIFT_ALERT_THRESHOLD` (0.25). The verdict SHALL NOT reject,
delay or otherwise change the promotion decision. A run with no champion, or whose champion has no stored summary, SHALL
record the status `no_baseline`. The gate-independent comparison SHALL NOT use the ALS factors themselves, whose values are
only defined up to a rotation. Where a second run is compared with the first, the second run uses a dataset on which the model genuinely improves by at least the `recsys-als` policy threshold (`ndcg@10` +1 %), so it is promoted and its drift is computed against the first run's champion sketches.

_Migration note (recsys-auto-train): the baseline moves from `recs:model:meta:<version>` `parameters.distribution` to the champion run's `drift_sketches.json`; a seeded v1 has no sketches, so the first run after migration reports `no_baseline`._

#### Scenario: The first run has no drift baseline

- **WHEN** the recsys job runs with no `champion` for `recsys-als`
- **THEN** the run summary and the run's params report the drift status `no_baseline`, and the model stores its
  distribution summary for the next run
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_drift.py` `test_first_run_has_no_baseline_and_stores_its_distribution`

#### Scenario: A second run records its drift against the first

- **WHEN** the recsys job runs a second time on a governed dataset on which the model improves `ndcg@10` by at least 1 % over the first run
- **THEN** the second run is promoted, its drift names the first run (the champion it replaces) as its baseline using that run's `drift_sketches.json`, reports a PSI and a level for each of
  `weight`, `user_items`, `item_users` and `top_score`, and flags none of them
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_drift.py` `test_baseline_from_champion_artifact`, `contexts/ai/recsys/tests/test_pipeline_drift.py` `test_seeded_champion_no_baseline`

#### Scenario: A drifted run is flagged and still decided by the gate

- **WHEN** the recsys job runs a second time with `DRIFT_ALERT_THRESHOLD` set to 0
- **THEN** the second run's drift is flagged for every feature, its run params carry the same verdict, and its promotion
  decision is the one the gate gives
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_drift.py` `test_a_zero_threshold_flags_every_feature_and_does_not_change_the_decision`

### Requirement: A run's drift can be exposed as Prometheus metrics

When `DRIFT_METRICS_PATH` is set, the run SHALL write its drift report there in Prometheus text format, replacing the
file atomically, with `recsys_feature_psi{feature,level}` per feature and `recsys_model_drift_alert` (1 when any feature
is flagged). Without a baseline there is no report and nothing is written.

#### Scenario: A drift report is written as Prometheus text

- **WHEN** the recsys job runs twice with `DRIFT_METRICS_PATH` set
- **THEN** the file holds a `recsys_feature_psi` line for each feature and a `recsys_model_drift_alert` line
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_drift_generation.py` `test_prometheus_file_is_written_atomically`

### Requirement: One request id names every call of one web request

The middleware of `buyer`, `seller` and `admin` SHALL mint one request id per request and SHALL replace any `x-request-id` the browser sent. The access
log line, the headers the page reads and the call that refreshes the session SHALL hold that id. Every gateway call of the request SHALL carry it as
`x-request-id`; an explicit id of the caller SHALL win, and a call outside a request SHALL carry a random id. The access log of `admin` SHALL hold the
path without the query.

#### Scenario: A browser cannot choose the request id
- **WHEN** a browser sends two requests with `x-request-id: chosen-by-browser`
- **THEN** each request is forwarded to the page with its own new id, and neither is `chosen-by-browser`
- **VERIFIED BY**: `packages/web/session/src/middleware.test.ts` `replaces a request id of the browser with a new one per request`

#### Scenario: The log line, the page and the refresh call hold the same id
- **WHEN** a request with an expired session passes the middleware of an app
- **THEN** its access log line ends with `request_id=<id>`, and the same id is in the forwarded header and in the refresh call
- **VERIFIED BY**: `apps/buyer/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`, `apps/seller/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`, `apps/admin/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`

#### Scenario: Two gateway calls of one page carry the same id
- **WHEN** a page makes two gateway calls while it serves a request with the id `req-page-1`
- **THEN** both calls carry `x-request-id: req-page-1`, and a call outside a request carries a random id
- **VERIFIED BY**: `packages/web/gateway-server/src/auth.test.ts` `two calls of one page carry the request id of the page`

#### Scenario: The admin access log holds no query
- **WHEN** an operator opens `/admin/users?q=0901234567`
- **THEN** the access log line holds `/admin/users` and not the query
- **VERIFIED BY**: `apps/admin/src/middleware.test.ts` `the access log holds the path without the query`

### Requirement: ai passes the request id to the services it calls

`ai` SHALL send the request id of the call it serves as `x-request-id` on its calls to `search` and `listing`.

#### Scenario: The assistant's search and listing calls carry the incoming id
- **WHEN** `ai` serves a call with the request id `req-42` and reads from `search` and `listing`
- **THEN** both calls carry `x-request-id: req-42`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_adapters.py` `test_outbound_calls_carry_the_request_id_of_the_served_call`

### Requirement: Services with an outbox export their backlog in compose
Every service that opens an outbox SHALL have the settings `OTEL_ENABLED`, `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_METRIC_EXPORT_INTERVAL` of the gateway in its compose entry. Telemetry SHALL stay off by default. `promotion` is exempt, because its outbox is being removed.

#### Scenario: A service with an outbox has the telemetry settings
- **WHEN** the non-test code of a unit calls `outbox.NewStore`
- **THEN** its compose entry has the three settings with the values of the gateway, and `OTEL_ENABLED` defaults to `false`
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_every_unit_with_an_outbox_exports_telemetry`

#### Scenario: A new outbox without settings is an error
- **WHEN** a unit opens an outbox and its compose entry lacks a setting
- **THEN** the test fails and names the unit
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_a_missing_setting_names_the_unit`

### Requirement: Compose and cluster load the same alert rules
The alert rules SHALL be the file `infra/observability/prometheus/rules/alerts.yml`. The compose Prometheus SHALL load it, and the ConfigMap `prometheus-rules` SHALL hold the same text.

#### Scenario: The compose Prometheus loads the rules
- **WHEN** the compose Prometheus starts
- **THEN** the rules folder is mounted read-only and matched by `rule_files`
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_the_compose_prometheus_loads_the_rules`

#### Scenario: A change of one copy only is an error
- **WHEN** the text of the file and of the ConfigMap differ
- **THEN** the test fails
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_the_cluster_copy_equals_the_rule_file`

### Requirement: A parked outbox row raises an alert
The alert `OutboxRowsParked` SHALL fire with severity `warning` when the maximum of the parked rows of a service has been above 0 for 5 minutes. It SHALL name the service and the runbook, and SHALL be raised once per service.

#### Scenario: A parked row fires after 5 minutes
- **WHEN** two replicas of `listing` report 1 parked row
- **THEN** no alert fires after 4 minutes, and exactly one fires for `listing` after 5 minutes
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_a_parked_row_fires_one_alert_after_five_minutes`

#### Scenario: Pending rows raise no error alert
- **WHEN** a service reports 0 parked rows and some that are pending or backing off
- **THEN** no alert fires
- **VERIFIED BY**: `infra/observability/tests/test_outbox_alert.py` `test_no_alert_without_a_parked_row`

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

### Requirement: One search finds the log lines of every service

The observability profile of the local stack SHALL hold a log store (Loki) and a collector (Alloy), and Grafana SHALL have a data source for the store.
Both SHALL be off in a plain start. The collector SHALL read only the containers of its own compose project and SHALL add the compose service as the
label `service`; the request id SHALL stay in the text of the line and SHALL NOT be a label. A line SHALL be kept for 24 hours and cut at 16 KB, and a
service that writes more than 200 lines per second over a long time SHALL lose lines. The web access logs, the Go services and `ai` SHALL write the
request id under the one name `request_id`.

#### Scenario: The log store is off by default
- **WHEN** the compose file is read
- **THEN** `loki` and `alloy` belong to the profile `observability`, and neither publishes a port
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_a_plain_up_starts_no_observability_or_langfuse_service`, `infra/observability/tests/test_log_search_files.py` `test_the_log_store_is_reached_through_grafana_only`

#### Scenario: Only the containers of this environment are read
- **WHEN** the collector starts in the compose project `p`
- **THEN** it asks Docker only for containers with the label `com.docker.compose.project=p`, reads the socket without root and skips its own lines
- **VERIFIED BY**: `infra/observability/tests/test_log_search_files.py` `test_the_collector_reads_its_own_compose_project_only`

#### Scenario: The size and the age of the logs are limited
- **WHEN** the settings of the store and the collector are read
- **THEN** lines are deleted after 24 hours, cut at 16 KB and limited to 200 per second and service
- **VERIFIED BY**: `infra/observability/tests/test_log_search_files.py` `test_the_size_and_the_age_of_the_logs_are_limited`

#### Scenario: The service is a label and the request id is not
- **WHEN** the collector labels a line
- **THEN** its only label is `service`
- **VERIFIED BY**: `infra/observability/tests/test_log_search_files.py` `test_the_service_is_the_only_label`

#### Scenario: Grafana finds the log store
- **WHEN** Grafana reads its provisioned data sources
- **THEN** one has the type `loki`, the uid `loki` and the address of the store
- **VERIFIED BY**: `infra/observability/tests/test_datasources_file.py` `test_loki_datasource_is_provisioned`

#### Scenario: Every kind of log line names the request id the same way
- **WHEN** a web app, a Go service and `ai` each write a line for the request `req-1`
- **THEN** each line holds the name `request_id` and the value `req-1`
- **VERIFIED BY**: `apps/buyer/src/middleware.test.ts` `the log line, the forwarded header and the refresh call hold one request id`, `packages/go/pkg/logx/logx_test.go` `TestHandlerAddsContextIDs`, `contexts/ai/ai/tests/unit/core/test_logging.py` `test_a_text_line_names_the_request_id`
