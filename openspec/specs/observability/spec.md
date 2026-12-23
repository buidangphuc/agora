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
additionally scrape `team-ai`'s existing Prometheus-text `/metrics`. In-cluster,
the Prometheus scrape config SHALL include the otel-collector exporter in addition
to the existing `team-ai` target.

#### Scenario: Prometheus exposes queryable service RPS after traffic

- **WHEN** traffic has been driven through the gateway and Prometheus has scraped
  at least one interval
- **THEN** a PromQL query for per-service request rate over the gateway RED series
  returns non-zero samples for the exercised services

#### Scenario: team-ai metrics remain scraped

- **WHEN** the compose and in-cluster Prometheus configs are applied
- **THEN** `team-ai`'s `/metrics` endpoint is a configured scrape target in both,
  and its request counter is queryable

### Requirement: Tracing is unchanged

This change SHALL NOT alter OpenTelemetry tracing or the Jaeger pipeline; the trace
exporter, propagation, and span behaviour remain as defined by ADR-0004.

#### Scenario: Traces still flow to Jaeger

- **WHEN** the gateway runs with observability enabled after this change
- **THEN** traces are still exported to the collector and visible in Jaeger,
  unchanged from before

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
