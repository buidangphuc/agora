# eval-snapshot Specification

## Purpose
The local copy of assistant trace metadata and judge scores that `eval` polls from Langfuse. Batches, feedback ownership,
behaviour joins and A/B guardrails read it instead of Langfuse.

## Requirements

### Requirement: Every assistant trace is snapshotted

Every `EVAL_LANGFUSE_POLL_INTERVAL` (default 60 s) the service SHALL read assistant traces (Langfuse tag `assistant`)
that are new or changed and store one row per trace in `eval_trace_snapshots`, idempotent on trace id, holding exactly:
trace id, `request_id` (trace metadata), HMAC user id (the trace user id as set by ai; empty on synthetic traces),
tags, feature (from tag `feature:<id>`), arm (from tag `arm:<id>`), `guard_verdict` (`pass|fail|error|none`), `latency_ms`,
`token_cost` (both from the trace metadata, as a number or as numeric text; NULL when missing, not a number, or not finite), the trace timestamp and `question_hash` (HMAC-SHA256 under `EVAL_USER_HMAC_KEY` of the lower-cased, whitespace-collapsed question; never the text; used by the repeat-question rule of `eval-covert`). Text (question, answer, cards, context) SHALL be copied into `eval_items` only for a trace selected into a batch (drawn items and the gold-pool items `CreateBatch` copies) or a
review item. Each poll SHALL also refresh the judge scores (`relevance`, `groundedness`, `safety_scope`, `language_tone`)
of the snapshotted traces into `eval_judge_scores`, so the latest Langfuse score replaces the earlier one. Snapshot rows
of real traces expire with the trace (see the retention requirement of `eval-service-ops`); rows of synthetic traces are
kept. Traces of a buyer erased by UserErased are not snapshotted again (erasure tombstone, see `eval-service-ops`). The poller is an internal worker: it has no RPC and is reachable by no principal. Feedback ownership checks,
behaviour joins, batch sampling and A/B guardrails read this snapshot, never Langfuse.

#### Scenario: ES-01 Every assistant trace gets a snapshot row
- **WHEN** Langfuse holds three traces tagged `assistant` (one also tagged `synthetic`, two real) and a poll cycle completes
- **THEN** `eval_trace_snapshots` holds three rows, each with the eleven pinned fields populated from the trace (the synthetic row has an empty HMAC user id; `question_hash` is a 64-char hex digest) and no question text, answer, card or context column exists on the table
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestSnapshotEveryAssistantTrace_ES01`

#### Scenario: ES-02 Polling again does not duplicate
- **WHEN** the same trace is seen by three consecutive polls
- **THEN** exactly one snapshot row exists for its trace id
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestSnapshotIdempotent_ES02`

#### Scenario: ES-03 Text is copied only for selected traces
- **WHEN** 100 assistant traces are snapshotted, 20 are drawn into a batch and 4 gold-pool items are copied by the same CreateBatch
- **THEN** `eval_items` holds text for exactly those 24 traces and none for the other 76
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/select_test.go` `TestTextOnlyForSelected_ES03`

#### Scenario: ES-04 A trace without optional fields is stored with unset values
- **WHEN** a trace has no tag `arm:<id>`, no token cost and no latency
- **THEN** the snapshot row holds NULL arm, token_cost and latency_ms and `guard_verdict` `none`
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestSnapshotOptionalFieldsNull_ES04`

#### Scenario: ES-05 A changed judge score replaces the earlier one
- **WHEN** a judge score on a snapshotted trace changes from pass to fail in Langfuse between two polls
- **THEN** after the second poll `eval_judge_scores` holds one row for that trace and judge with verdict fail
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestJudgeScoresRefreshedEachPoll_ES05`

#### Scenario: ES-06 A trace without request_id is skipped
- **WHEN** a trace tagged `assistant` has no metadata `request_id`
- **THEN** no snapshot row is stored for it, `eval_snapshot_skipped_total{reason="no_request_id"}` increases by 1 and the other traces of the page are stored
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestSnapshotSkipsTraceWithoutRequestID_ES06`

#### Scenario: ES-07 A poll failure leaves the snapshot intact
- **WHEN** Langfuse returns an error during a poll cycle after 10 rows are stored
- **THEN** the 10 rows are unchanged, `eval_langfuse_poll_errors_total` increases by 1 and the next cycle runs
- **VERIFIED BY**: `contexts/ai/eval/internal/snapshot/poll_test.go` `TestSnapshotPollErrorKeepsRows_ES07`

#### Scenario: ES-08 Figures sent as text are read
- **WHEN** the metadata of a trace is exactly what ai exports, with `latency_ms` and `token_cost` as numeric text
- **THEN** the snapshot SHALL hold both numbers
- **VERIFIED BY**: `contexts/ai/eval/internal/langfuse/client_test.go` `TestFiguresOfTheAssistantTraceAreRead`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_exported_metadata_equals_the_sample_that_eval_parses`

#### Scenario: ES-09 A figure that is no number is unset
- **WHEN** `latency_ms` or `token_cost` is `NaN`, infinite, empty, or not a number
- **THEN** that column SHALL be NULL
- **VERIFIED BY**: `contexts/ai/eval/internal/langfuse/client_test.go` `TestAFigureThatIsNoNumberIsUnset`
