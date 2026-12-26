## MODIFIED Requirements

### Requirement: Dashboards read a view-only contract

The database bootstrap SHALL create schema `eval_dash` and role `eval_ro`, and the migrations SHALL fill the schema with exactly the views `l1_pass_rate`,
`judge_pass_rate`, `judge_human_agreement`, `labeler_reliability` and `ab_arm_metrics`, and nothing else.
The login password of `eval_ro` SHALL come from env `EVAL_RO_PASSWORD` of the database (default `eval_ro_local`), and the role SHALL have USAGE on
schema `eval_dash` and SELECT on those five views only. No migration SHALL name a role or a password. `eval_ro` SHALL have no privilege on any base table or on any
other schema, and no INSERT, UPDATE, DELETE, TRUNCATE or DDL privilege. View `labeler_reliability` SHALL expose the
labeller pseudonym only, never the identity user id or any critique (an erased labeller shows the constant `erased`). No view SHALL expose critique,
edited answer, question, answer, trace id, request_id or user id. The views SHALL expose exactly these columns (`ts` is a timestamptz bucket start):
`l1_pass_rate(ts, feature, scenario, passed, total)` (`scenario` is NULL because RecordEvalRun carries no case ids),
`judge_pass_rate(ts, judge, criterion, passed, total)`, `judge_human_agreement(ts, judge, fail_precision, fail_recall, n_traces)`,
`labeler_reliability(ts, labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight)` and
`ab_arm_metrics(arm, day, replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost)`, the last because A/B guardrails
are read from it rather than from Prometheus. `judge_human_agreement` SHALL use the same eligible, reliability-weighted
consensus per trace and criterion as `GetJudgeAgreement` (labels of source `batch` or `moderator_review`; each labeller's
weight as last refreshed with `labeler_reliability`, 1 for a labeller without figures; weight 0 excluded; FAIL when the FAIL
weight exceeds half the total), then tally per judge and UTC trace day `fail_precision`, `fail_recall` and `n_traces`, the
number of compared traces (the API's `compared`). The labeller weights it reads sit in a service-schema table that
`eval_ro` cannot read and that UserErased re-keys to the labeller's tombstone. The Grafana datasource
and `GRAFANA_EVAL_DB_PASSWORD` (compose default `${EVAL_RO_PASSWORD:-eval_ro_local}`) wiring belong to `eval-dashboards`.

#### Scenario: EO-07 The read-only role cannot read base tables
- **WHEN** role eval_ro runs SELECT on `eval_labels`, `eval_items`, `eval_tasks` or `eval_review_items` in the service schema
- **THEN** Postgres rejects each with permission denied, while SELECT on each of the five `eval_dash` views succeeds
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestReadOnlyRoleGrants_EO07`

#### Scenario: EO-19 The read-only role cannot write
- **WHEN** role eval_ro runs INSERT, UPDATE, DELETE, TRUNCATE or CREATE TABLE against `eval_dash` views or the service schema
- **THEN** Postgres rejects each with permission denied and no row changes
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestReadOnlyRoleCannotWrite_EO19`

#### Scenario: EO-20 The migrations create the contract
- **WHEN** the migrations run on an `eval_db` made by the bootstrap
- **THEN** schema `eval_dash` holds exactly the five named views, role `eval_ro` exists, and re-running the migration succeeds without change
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestMigrationsCreateContract_EO20`

#### Scenario: EO-21 The reliability view exposes the pseudonym only
- **WHEN** role eval_ro selects from `eval_dash.labeler_reliability` after a labeller with a known identity user id has answered controls, and again after UserErased for that labeller
- **THEN** the first read shows `labeler_pseudonym` equal to the 16-hex-char pseudonym and no column or row value equals the identity user id; the second read shows `labeler_pseudonym` `erased` and HMAC(`EVAL_PSEUDONYM_KEY`, user id) appears in no value of the view; when two labellers are erased the view holds two separate rows, each with `labeler_pseudonym` `erased` and its own figures (they are never merged)
- **VERIFIED BY**: `contexts/ai/eval/internal/store/labeler_stats_test.go` `TestLabelerStatsFeedTheReliabilityView_EO21`

#### Scenario: EO-23 The read-only role logs in with the configured password
- **WHEN** the bootstrap runs with EVAL_RO_PASSWORD unset, then with EVAL_RO_PASSWORD=s3cret
- **THEN** eval_ro logs in with "eval_ro_local" in the first case and with "s3cret" in the second, and wrong passwords are rejected
- **VERIFIED BY**: `infra/observability/tests/test_dashboard_queries.py` `test_the_read_only_role_logs_in_with_the_configured_password`

#### Scenario: EO-24 The arm view carries exactly the pinned columns
- **WHEN** arm A has 100 replies, card click rate 0.2, add-to-cart rate 0.1, error rate 0.05, p95 latency 95 ms and mean token cost 0.002 for a day and eval_ro selects from `ab_arm_metrics`
- **THEN** the column list equals exactly `arm, day, replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost` and the A row holds 100, 0.2, 0.1, 0.05, 95 and 0.002 in them
- **VERIFIED BY**: `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`, `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestArmGuardrails`

#### Scenario: EO-26 The other views carry exactly the pinned columns
- **WHEN** eval_ro lists the columns of `l1_pass_rate`, `judge_pass_rate`, `judge_human_agreement` and `labeler_reliability`
- **THEN** the column lists equal exactly `ts, feature, scenario, passed, total`; `ts, judge, criterion, passed, total`; `ts, judge, fail_precision, fail_recall, n_traces`; and `ts, labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight`, with `ts` of type timestamptz
- **VERIFIED BY**: `contexts/ai/eval/internal/store/grants_test.go` `TestViewColumnsExact_EO26_EO24`

#### Scenario: EO-27 The agreement view ignores a weight-0 label like the API
- **WHEN** a judge marked a trace FAIL, a weight-1 labeller labelled it PASS and a weight-0 labeller labelled it FAIL (source `batch`), and the labeller figures are refreshed
- **THEN** `judge_human_agreement` shows for that judge fail_precision 0, fail_recall NULL and n_traces 1 at the trace's UTC day, equal to GetJudgeAgreement's precision_fail and compared
- **VERIFIED BY**: `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`, `contexts/ai/eval/internal/store/agreement_view_test.go` `TestAgreementViewUsesWeightedConsensus`; `contexts/ai/eval/internal/store/agreement_view_test.go` `TestAgreementViewUsesWeightedConsensus`

#### Scenario: EO-28 The agreement view tallies one consensus per trace
- **WHEN** three traces each carry three weight-1 labels whose majority differs from some single labels
- **THEN** `judge_human_agreement` fail_precision, fail_recall and n_traces equal GetJudgeAgreement's precision_fail, recall_fail and compared for the same day
- **VERIFIED BY**: `contexts/ai/eval/internal/store/agreement_view_test.go` `TestAgreementViewMatchesAPIWithoutReliabilityStats`

#### Scenario: EO-29 An erased labeller's weight loses attribution
- **WHEN** UserErased arrives for a labeller who has a stored weight
- **THEN** no weight row holds the labeller's id and one tombstoned row keeps the weight
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/consumer_test.go` `TestErasedLabellerWeightLosesAttribution`

#### Scenario: EO-22 The views reflect stored data
- **WHEN** run r1 records price 18 of 20, the next snapshot poll has completed, and arm A has 100 impressions with 20 card clicks
- **THEN** `l1_pass_rate` shows 0.9 for price, `judge_human_agreement` shows fail_precision and fail_recall per judge with n_traces, `judge_pass_rate` shows each judge's pass share per day, and `ab_arm_metrics` shows card click rate 0.2 for A
- **VERIFIED BY**: `contexts/ai/eval/internal/store/dash_views_test.go` `TestDashViewsReflectStoredRunsAndJudgeScores`

### Requirement: The service is deployable and healthy

The service SHALL run as `eval` on gRPC port 50067 (gateway upstream key `UPSTREAM_EVAL_ADDR`) behind `eval-migrate`, as a non-root user, with Postgres
`eval_db` as role `eval_app`, and report health through the go-sdk health endpoint.

#### Scenario: EO-16 The service starts after migration
- **WHEN** the compose stack starts eval-migrate then eval
- **THEN** the health endpoint reports serving and `eval_db` holds the migrated tables
- **VERIFIED BY**: `contexts/ai/eval/internal/app/app_test.go` `TestServiceStartsAfterMigration_EO16`

#### Scenario: EO-17 A missing database fails startup
- **WHEN** DATABASE_URL is unset or the database is unreachable
- **THEN** the process exits non-zero with an error and does not serve
- **VERIFIED BY**: `contexts/ai/eval/internal/app/app_test.go` `TestStartFailsWithoutDatabase_EO17`
