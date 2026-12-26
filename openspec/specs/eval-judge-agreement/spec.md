# eval-judge-agreement Specification

## Purpose
How well the LLM judges agree with the reliability-weighted human consensus, and how human batch labels are written back to
Langfuse under a pseudonym.

## Requirements

### Requirement: Judge-human agreement is precision and recall of fail

`EvalAdminService.GetJudgeAgreement(GetJudgeAgreementRequest { from_day, to_day, judge }) → { repeated JudgeAgreement rows }`, with
`JudgeAgreement { judge, day, precision_fail, recall_fail, compared }`, SHALL require scope `eval.admin` and, for each judge
(Langfuse score name of a non-human score: `relevance`, `groundedness`, `safety_scope`, `language_tone`; categorical pass|fail with boolean
fallback; empty `judge` = all four), compare its verdict, as last refreshed by the snapshot poll (agreement is recomputed from the refreshed scores on each snapshot poll), with the reliability-weighted human consensus on the same traces (consensus uses labels of source `batch` and `moderator_review` only; buyer thumbs and behaviour labels never count), and report precision and recall
of `fail` per day over the requested range (days are UTC dates, from_day and to_day inclusive; the day of an item is the UTC date of its trace
timestamp). Consensus is FAIL when the summed weight of FAIL labels exceeds half the total weight; items with total weight 0 are excluded.
`compared` is the item count behind each row.

#### Scenario: EJ-01 Precision and recall are computed
- **WHEN** a judge marked 10 items fail, humans agree on 8 of them, humans failed 4 further items the judge passed, and 4 more items were passed by both
- **THEN** GetJudgeAgreement shows precision_fail 0.8 and recall_fail 0.667 (8 of 12) with compared 18
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/agreement_test.go` `TestGetJudgeAgreementPrecisionRecall_EJ01`

#### Scenario: EJ-02 Weight 0 humans do not move the numbers
- **WHEN** a weight-0 labeller disagrees with a weight-1 labeller on every shared item
- **THEN** precision and recall equal those computed from the weight-1 labeller alone
- **VERIFIED BY**: `contexts/ai/eval/internal/agreement/agreement_test.go` `TestWeightedConsensus_EJ02`

#### Scenario: EJ-13 Only batch and moderator labels form the consensus
- **WHEN** an item has one weight-1 batch PASS label, a buyer thumb FAIL and a behaviour FAIL label, and another item has only a moderator_review FAIL label
- **THEN** the first item's consensus is PASS and the second's is FAIL (moderator label weight 1)
- **VERIFIED BY**: `contexts/ai/eval/internal/agreement/agreement_test.go` `TestConsensusBatchAndModeratorOnly_EJ13`

#### Scenario: EJ-03 No human labels gives an unset row
- **WHEN** a judge has verdicts on a day but no item has a weighted human label
- **THEN** the report holds a row for that judge and day with compared 0 and unset precision_fail and recall_fail, and the call succeeds
- **VERIFIED BY**: `contexts/ai/eval/internal/agreement/agreement_test.go` `TestEmptyAgreement_EJ03`

#### Scenario: EJ-04 Judges are reported separately
- **WHEN** two judges with different score names scored the same items and `judge` is empty
- **THEN** the report holds one row per judge per day
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/agreement_test.go` `TestGetJudgeAgreementSeparatePerJudge_EJ04`, `contexts/ai/eval/internal/snapshot/poll_test.go` `TestJudgeScoresRefreshedEachPoll_ES05`

#### Scenario: EJ-05 An inverted range or unknown judge is rejected
- **WHEN** an admin requests a range whose to_day precedes its from_day, or a judge named "tone"
- **THEN** each call fails INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/agreement_test.go` `TestGetJudgeAgreementRejectsBadRequests_EJ05`

#### Scenario: EJ-06 A labeler cannot read agreement
- **WHEN** a labeler calls GetJudgeAgreement
- **THEN** the call fails PERMISSION_DENIED
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/agreement_test.go` `TestGetJudgeAgreementDeniedToLabeler_EJ06`

#### Scenario: EJ-11 The day bucket is the trace timestamp in UTC
- **WHEN** one labelled trace has timestamp 2026-11-29T23:59:59Z and another 2026-11-30T00:00:00Z, labelled on the same later date
- **THEN** the report holds a row for 2026-11-29 with compared 1 and a row for 2026-11-30 with compared 1
- **VERIFIED BY**: `contexts/ai/eval/internal/agreement/agreement_test.go` `TestDayBucketIsTraceTimestampUTC_EJ11`

### Requirement: Labels are written back to Langfuse with a pseudonym

For every stored batch label the service SHALL write a Langfuse score named `human_<criterion>` (criterion as set on the batch), data type
CATEGORICAL with string value `pass` or `fail`, on the item's trace, with metadata key `labeller` set to the labeller pseudonym (HMAC-SHA256 of the
labeller id with `EVAL_PSEUDONYM_KEY`, hex, first 16 chars), through an asynchronous retried queue with a deterministic score id. Buyer thumbs,
behaviour labels and moderator review labels SHALL NOT be written to Langfuse. The write-back worker is internal: it has no RPC.

#### Scenario: EJ-07 The score appears on the trace
- **WHEN** a labeler submits FAIL for a synthetic item of a batch with criterion `relevance`
- **THEN** within 30 s the Langfuse trace holds a CATEGORICAL score `human_relevance` with string value `fail` and metadata `labeller` equal to a 16-hex-char string that is not the identity user id
- **VERIFIED BY**: `contexts/ai/eval/internal/langfuse/client_test.go` `TestCreateScoreWritesCategorical_ES05`; `contexts/ai/eval/internal/langfuse/client_test.go` `TestCreateScoreSendsTheLabellerPseudonym`; `contexts/ai/eval/internal/rpc/writeback_flow_test.go` `TestSubmitLabelEnqueuesAndWorkerWritesScore_EJ07`; `contexts/ai/eval/internal/writeback/worker_test.go` `TestBatchLabelWrittenAsCategoricalScore_EJ07`

#### Scenario: EJ-08 A Langfuse outage does not fail the submit
- **WHEN** Langfuse is unavailable while a labeler submits
- **THEN** SubmitLabel succeeds and the write-back is delivered once Langfuse returns, exactly one score per label
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/submitlabel_test.go` `TestSubmitLabelP95_EB22`; `contexts/ai/eval/internal/rpc/writeback_flow_test.go` `TestSubmitLabelSucceedsWhenScoresUnavailable_EJ08`; `contexts/ai/eval/internal/writeback/worker_test.go` `TestOutageThenDeliveredExactlyOnce_EJ08`

#### Scenario: EJ-09 A real trace score carries no text
- **WHEN** an admin labels a real trace with a critique
- **THEN** the Langfuse score comment is empty and the critique stays only in eval_db
- **VERIFIED BY**: `contexts/ai/eval/internal/writeback/worker_test.go` `TestRealTraceScoreCarriesNoText_EJ09`; `contexts/ai/eval/internal/rpc/writeback_flow_test.go` `TestAdminRealTraceWritebackHasNoComment_EJ09`

#### Scenario: EJ-10 Pseudonyms are stable and not reversible by clients
- **WHEN** the same labeller submits two labels
- **THEN** both scores carry the same `labeller` metadata and no response of any RPC returns the key or the id behind it to a labeler
- **VERIFIED BY**: `contexts/ai/eval/internal/writeback/pseudonym_test.go` `TestPseudonymStable_EJ10`

#### Scenario: EJ-12 Covert labels are not written to Langfuse
- **WHEN** a consenting buyer sends a thumb and an admin resolves a review item
- **THEN** no `human_*` score is created on either trace
- **VERIFIED BY**: `contexts/ai/eval/internal/writeback/worker_test.go` `TestCovertLabelsNotWritten_EJ12`
