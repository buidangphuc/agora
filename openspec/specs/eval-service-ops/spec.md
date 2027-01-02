# eval-service-ops Specification

## Purpose
How `eval` runs: stored L1 run summaries, metrics, the view-only dashboard contract, retention of real-trace data, erasure
of a user's data, and deployment and health.

## Requirements

### Requirement: L1 run summaries are stored

`EvalAdminService.RecordEvalRun(RecordEvalRunRequest { run_id, commit_sha, suite, repeated FeatureResult { feature, passed,
total, tolerated_failure_rate } })` SHALL store a run summary (run id, commit sha, suite, per-feature pass rate, counts and
tolerated failure rate, timestamp; no case ids). It SHALL require scope `eval.run`, held only by service principal `service-ai`
and granted to no role; scope `eval.admin` SHALL NOT authorise it. Storage is idempotent on (run id, feature).

#### Scenario: EO-01 A run summary is stored
- **WHEN** principal `service-ai` with scope `eval.run` records run "r1", commit "abc123", suite "l1" with feature price passed 18 of total 20
- **THEN** the run history shows pass rate 0.9 for price under r1 and metric `eval_l1_pass_rate{feature="price"}` is 0.9
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestRecordEvalRunStoresSummary_EO01`

#### Scenario: EO-02 A repeated run id does not duplicate
- **WHEN** the same run id and feature are recorded twice with different counts
- **THEN** one row exists and it holds the second counts
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestRepeatedRunIDDoesNotDuplicate_EO02`

#### Scenario: EO-03 Impossible counts are rejected
- **WHEN** passed exceeds total, a count is negative, tolerated_failure_rate is outside 0..1, or the run id, commit sha or feature is empty
- **THEN** the call fails INVALID_ARGUMENT and nothing is stored
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestImpossibleCountsRejected_EO03`

#### Scenario: EO-04 Only service-ai records runs
- **WHEN** a principal with only `ai:use`, only `eval.label`, or an admin holding `eval.admin` but not `eval.run` calls RecordEvalRun
- **THEN** the call fails PERMISSION_DENIED and nothing is stored
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestOnlyServiceAIRecordsRuns_EO04`

#### Scenario: EO-18 A run with zero total is stored without a rate
- **WHEN** `service-ai` records a feature with passed 0 and total 0
- **THEN** the call succeeds and the feature's pass rate is unset, not 0 or NaN
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestZeroTotalHasNoRate_EO18`

### Requirement: Metrics

The service SHALL expose Prometheus metrics `eval_next_task_seconds` (histogram), `eval_labels_total{mode,source}`,
`eval_labeller_reliability{labeller,metric}` (labeller = pseudonym), `eval_judge_precision{judge}`,
`eval_judge_recall{judge}`, `eval_l1_pass_rate{feature}`, `eval_ab_card_click_rate{arm}`,
`eval_ab_add_to_cart_rate{arm}`, `eval_writeback_pending` and the error counters named in other requirements.

#### Scenario: EO-05 Metrics reflect activity
- **WHEN** a labeler submits one label
- **THEN** `eval_labels_total{mode="blind",source="batch"}` increases by 1 on /metrics
- **VERIFIED BY**: `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`, `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestMetricsReflectLabelSubmission_EO05`

#### Scenario: EO-06 Metrics hold no personal data
- **WHEN** /metrics is scraped after labelling and feedback
- **THEN** no label value equals an identity user id, HMAC user id, trace id or request_id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestMetricsHoldNoIdentifiers_EO06`

#### Scenario: EO-25 A rejected run does not change metrics
- **WHEN** RecordEvalRun is rejected (INVALID_ARGUMENT or PERMISSION_DENIED) after a stored run gave `eval_l1_pass_rate{feature="price"}` 0.9
- **THEN** the metric still reads 0.9 and no run row was added
- **VERIFIED BY**: `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`, `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestRejectedRunLeavesMetricsUnchanged_EO25`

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

### Requirement: Real-trace labels expire with the trace

A label, critique, edited answer, buyer thumb, behaviour label, review item, text copy (`eval_items`) or trace snapshot row (`eval_trace_snapshots`) tied to a real trace SHALL be deleted
when the trace is older than `EVAL_REAL_LABEL_RETENTION_DAYS`, together with its Langfuse `human_*` score. Data tied to synthetic traces SHALL be kept.
A review item without a trace snapshot SHALL expire by its own stored trace time, with the labels and `human_*` scores of its trace.
The sweeper is an internal worker: it has no RPC.

#### Scenario: EO-08 An expired real label is deleted
- **WHEN** retention is 90 days and a real trace is 91 days old with a label, critique and edited answer
- **THEN** after the next sweep those rows, the text copy and the trace snapshot row are gone and the Langfuse score is deleted
- **VERIFIED BY**: `contexts/ai/eval/internal/retention/sweep_test.go` `TestExpiredRealLabelDeleted_EO08`, `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`

#### Scenario: EO-09 A trace at the boundary is kept
- **WHEN** a real trace is 89 days old at retention 90
- **THEN** its rows remain after the sweep
- **VERIFIED BY**: `contexts/ai/eval/internal/retention/sweep_test.go` `TestRetentionBoundary_EO09`

#### Scenario: EO-10 Synthetic labels are never swept
- **WHEN** a synthetic trace is 400 days old with labels
- **THEN** its rows remain after the sweep
- **VERIFIED BY**: `contexts/ai/eval/internal/retention/sweep_test.go` `TestSyntheticKept_EO10`

#### Scenario: EO-11 A failed Langfuse delete is retried, not forgotten
- **WHEN** the Langfuse score delete fails during a sweep
- **THEN** the local rows are deleted and the score delete stays queued until it succeeds
- **VERIFIED BY**: `contexts/ai/eval/internal/retention/sweep_test.go` `TestScoreDeleteRetried_EO11`

#### Scenario: EO-30 An orphan review item past retention is deleted
- **WHEN** retention is 90 days and review items without a snapshot have trace times 91 and 89 days ago, the older one with a moderator label and a Langfuse `human_*` score
- **THEN** after the next sweep the 91-day review item, its label and its score are gone and the 89-day review item remains
- **VERIFIED BY**: `contexts/ai/eval/internal/retention/sweep_test.go` `TestOrphanReviewRowPastRetentionDeleted`

### Requirement: UserErased deletes the user's eval data

On `identity.events/UserErased` the service SHALL delete the labels, buyer thumbs, behaviour labels, review items, text copies and trace snapshot rows
tied to traces whose HMAC user id equals the erased user's, and the user's pending votes, and, if the user was a labeller, SHALL replace the
labeller id on their labels with a tombstone while keeping the labels on synthetic traces. The consumer SHALL be idempotent on event id. The consumer is internal: it has no RPC.
For an erased buyer it SHALL also store an erasure tombstone holding only the HMAC user id (`eval_erased_users`, never the raw
id), in the same transaction as the deletion. The snapshot poller (including its judge-score refresh) and the review selector
SHALL skip traces whose HMAC user id has a tombstone, checking it in the same transaction as their insert under a per-user lock
shared with the erasure, so an ingest in flight when the erasure commits cannot leave or recreate that user's rows.

#### Scenario: EO-12 A buyer's data is deleted
- **WHEN** UserErased arrives for a buyer who has a thumb, a behaviour label and a review item on their traces
- **THEN** within 60 s none of those rows, the text copies or the trace snapshot rows exist and the Langfuse `human_*` scores on those traces are deleted
- **VERIFIED BY**: `contexts/ai/eval/internal/langfuse/client_test.go` `TestDeleteScoreCallsDeleteByID_ES05`; `contexts/ai/eval/internal/erasure/consumer_test.go` `TestBuyerDataDeleted_EO12`

#### Scenario: EO-13 A replayed event changes nothing
- **WHEN** the same event id is delivered twice
- **THEN** the second delivery deletes nothing more and no error is logged
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/consumer_test.go` `TestErasureIdempotent_EO13`

#### Scenario: EO-14 A malformed event is rejected without blocking
- **WHEN** an event cannot be decoded, or a `UserErased` has an empty user_id or event id
- **THEN** it is parked on `identity.events.eval.dlq` without retry, counter `eval_erasure_malformed_total` increases by 1 and the next event is processed
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/consumer_test.go` `TestMalformedEventIsPermanent_EO14`, `TestUnreadableEventIsPermanentAndCounted_EO14`

#### Scenario: EO-15 An erased labeller loses attribution
- **WHEN** UserErased arrives for a labeller with labels on synthetic traces
- **THEN** the labels remain, the labeller id is a tombstone unique per erased labeller (two erased labellers stay separate), and no pseudonym can be recomputed from it
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/consumer_test.go` `TestErasedLabellerLosesAttribution_EO15`

#### Scenario: EO-31 An erased buyer's traces are not ingested again
- **WHEN** UserErased arrives for a buyer whose assistant traces stay in Langfuse, and the snapshot poller and review selector run again
- **THEN** a tombstone with the buyer's HMAC user id (not the raw id) exists, and neither a snapshot row nor a review item exists for those traces, while another buyer's traces are still ingested
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/ingest_test.go` `TestErasureWritesHMACTombstone`, `TestErasedBuyerTracesNotReingested`

#### Scenario: EO-32 An ingest in flight cannot recreate erased data
- **WHEN** the snapshot poller or the review selector is inserting a trace of a buyer while UserErased for that buyer is handled
- **THEN** after both finish no snapshot row or review item exists for that trace
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/ingest_test.go` `TestInflightIngestCannotRecreateErasedData`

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

### Requirement: A refused eval call names its reason and field

Every rule of an eval form that a user can hit SHALL carry an ErrorInfo reason of the domain `eval`, with the name of the wrong field as metadata, so that no client reads the message text.

#### Scenario: Eval refusals: A wrong field is named

- **WHEN** staff send a form with an invalid field
- **THEN** the call fails and the reason carries `field`
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/refusal_test.go` `TestARefusedEvalFieldNamesItsReason`

### Requirement: A rejection of an AI answer has a code

`ResolveReviewItem` with a failed verdict SHALL need a code (`wrong_fact`, `ungrounded`, `unsafe`, `off_topic`, `tone`, `other`); the note is optional, required for `other`, at most 500 characters. The eval tables SHALL hold CHECKs for verdict, criterion, audience, kind and status, and a review item SHALL have a code exactly when its verdict is `fail`, with a note for `other`.

#### Scenario: Eval refusals: A rejection needs a code

- **WHEN** an item is failed without a code, or with `other` and no note
- **THEN** it is refused with its reason
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/refusal_test.go` `TestARejectionNeedsACode`

#### Scenario: Eval refusals: The database holds the eval codes

- **WHEN** a row with an unknown code, a fail without a code, `other` without a note or a code on a pass is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/ai/eval/internal/store/checks_pg_test.go` `TestTheChecksOfEvalMatchTheGoRules`
