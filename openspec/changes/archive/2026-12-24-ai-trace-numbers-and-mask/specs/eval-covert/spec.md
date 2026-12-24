## MODIFIED Requirements

### Requirement: Behaviour labels and A/B aggregates come from the Parquet export

Every `EVAL_ANALYTICS_PULL_INTERVAL` the service SHALL read the `analytics` Parquet export, join AI beacon events
to the trace snapshot on `impressionId` = `request_id` (an impression whose trace is not yet snapshotted is skipped and picked up by a later pull), and use only events of users whose analytics
consent is confirmed by `GetUserConsent`. From them it SHALL store (a) weak labels with mode `covert`, source `behaviour`, one per request_id: click on a
suggested card or add-to-cart = PASS; the same question asked again = FAIL, where "asked again" means that the same HMAC user (snapshot HMAC user id) has another snapshotted trace with the same `question_hash` (the Parquet export has session_id, principal_id and impression_id but no question text, so the snapshot's `question_hash` is used, never text) whose trace timestamp is at most 30 minutes after the
earlier one (the FAIL goes to the earlier reply); a click or add-to-cart on a reply always wins over a repeat FAIL; and (b) per-day, per-arm aggregates in `eval_ab_daily`,
where the day is the UTC date of the trace timestamp and the arm comes from the snapshot: `replies` (non-synthetic snapshotted traces of that arm and day), impressions, card click rate and add-to-cart rate from consented events only, and
guardrail figures from the non-synthetic snapshotted traces of that arm and day: error rate (traces tagged `guard_error` over all traces), p95 latency (nearest rank) and mean token cost, each over the traces that carry the figure and NULL when none does.
Label rows keep the identity user id for consent re-verification. Pulls SHALL be idempotent. The pull is an internal job: it has no RPC.

#### Scenario: ER-16 Behaviour yields weak labels
- **WHEN** the export holds a card click, an add-to-cart and a repeated question for three consenting impressions
- **THEN** the store holds two PASS and one FAIL behaviour labels keyed by request_id
- **VERIFIED BY**: `e2e/tests/e2e/features/eval/behaviour_labels.feature` `Behaviour yields weak labels`

#### Scenario: ER-31 The repeat window is 30 minutes
- **WHEN** a user's snapshotted trace has the same `question_hash` as their earlier trace exactly 30 minutes later, and another such trace 31 minutes after the earlier one
- **THEN** the first yields a FAIL label on the earlier reply and the second yields no label
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestRepeatWindowBoundary`

#### Scenario: ER-32 A different question or another user is not a repeat
- **WHEN** a user's trace is followed by a trace with a different `question_hash` from the same user, and by a trace with the same `question_hash` from another HMAC user, within 30 minutes
- **THEN** no label is created for either
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestRepeatNeedsSameHashAndUser`

#### Scenario: ER-33 A click wins over a repeat
- **WHEN** a reply is clicked and its question is asked again within 30 minutes
- **THEN** exactly one behaviour label exists for that request_id and it is PASS
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestClickBeatsRepeat`

#### Scenario: ER-17 Rows without consent are dropped
- **WHEN** the export holds a click for a user without analytics consent
- **THEN** no label exists for that impression and `eval_behaviour_rows_dropped_total{reason="no_consent"}` increases by 1
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestUnconsentedRowsDropped_ER17`; `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`

#### Scenario: ER-18 A pull run twice stores the same rows
- **WHEN** the same export is pulled twice
- **THEN** label and aggregate row counts are identical after both pulls
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestPullIdempotent`

#### Scenario: ER-19 Arm aggregates are computed
- **WHEN** arm A has 100 consented impressions with 20 card clicks and 10 add-to-carts and arm B has 100 with 30 and 15
- **THEN** the aggregates show card click rate 0.2 and add-to-cart rate 0.1 for A and 0.3 and 0.15 for B
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestArmAggregates_ER19`

#### Scenario: ER-30 Aggregates ignore unconsented events
- **WHEN** arm A has 100 impressions with 20 clicks from consenting users and 50 further impressions with 50 clicks from users without consent
- **THEN** the aggregate for A counts 100 impressions and card click rate 0.2
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestAggregatesConsentedOnly`

#### Scenario: ER-26 Arm guardrails are computed
- **WHEN** arm A has 100 real traces for a day, 5 tagged guard_error, latencies 1..100 ms and a token cost of 0.002 each, and 20 synthetic traces with latency 5000 ms
- **THEN** the aggregates show replies 100, error rate 0.05, p95 latency 95 ms and mean token cost 0.002 for A
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestArmGuardrails`

#### Scenario: ER-37 The aggregate day is the trace timestamp in UTC
- **WHEN** arm A has one trace at 2026-11-29T23:59:59Z and one at 2026-11-30T00:00:00Z
- **THEN** `eval_ab_daily` holds one row for each of the days 2026-11-29 and 2026-11-30 with replies 1
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestDayBucketUTC`

#### Scenario: ER-20 An absent or malformed export is survived
- **WHEN** the export directory is missing or a file is corrupt
- **THEN** the pull logs an error, `eval_analytics_pull_errors_total` increases by 1 and the service keeps serving RPCs
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestPullErrorSurvived`

#### Scenario: ER-21 An impression without a trace is skipped
- **WHEN** an export row has an impressionId that matches no snapshotted trace
- **THEN** the row creates no label and no aggregate contribution
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestUnknownImpressionSkipped`

#### Scenario: ER-36 A late snapshot is labelled by a later pull
- **WHEN** an export click matches a trace snapshotted only after the first pull, and a second pull runs
- **THEN** the first pull creates no label and the second creates one PASS label
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestLateSnapshotLabelledLater`

#### Scenario: ER-46 An arm without figures has no latency and no cost
- **WHEN** no trace of an arm and day carries a latency or a token cost
- **THEN** the aggregate SHALL hold NULL for the p95 latency and for the mean token cost, not 0
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestArmWithoutFiguresHasNoLatencyAndNoCost`
