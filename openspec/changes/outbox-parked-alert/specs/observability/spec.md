## ADDED Requirements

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
