## ADDED Requirements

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
