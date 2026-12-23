# eval-batches Specification

## Purpose
How an admin draws a batch of assistant replies for labelling, how each labeller works through it, and how one verdict per
task is stored. A batch never stores the items of an erased user.

## Requirements

### Requirement: A batch never stores an erased user's items

`CreateBatch` SHALL read the `user_hmac` of every drawn trace from the snapshot, and inside the transaction that inserts the batch and its items SHALL take the shared ingest lock of each distinct non-empty `user_hmac` (the lock the erasure takes exclusively) and SHALL skip every item, and every double of it, whose user has an erasure tombstone. A batch smaller than the requested `size` SHALL be stored normally; `GetBatchReport.size` (stored ordinary items) SHALL show the shortfall. Gold and consensus items, which carry no buyer attribution, SHALL be unaffected. `CreateBatch` SHALL remain restricted to scope `eval.admin`.

#### Scenario: An erasure committed during the fetch leaves no item
- **GIVEN** a snapshot of 5 real traces of buyer U among 20 drawn and an erasure of U that commits after the draw and before the insert
- **WHEN** `CreateBatch` inserts the batch
- **THEN** no `eval_items` row for U's traces exists and GetBatchReport shows size 15
- **VERIFIED BY**: `eval` internal/rpc TestCreateBatchSkipsUserErasedAfterDraw

#### Scenario: An erasure waits for an insert in flight and then deletes its rows
- **WHEN** a `CreateBatch` insert transaction holding U's ingest lock is running and an erasure of U starts
- **THEN** the erasure blocks until the insert commits, then deletes the inserted items of U's traces
- **VERIFIED BY**: `eval` internal/store TestCreateBatchLockOrdersWithErasure_Postgres

#### Scenario: A batch of users who are not erased is unchanged
- **WHEN** no drawn trace belongs to an erased user
- **THEN** the batch holds the requested size and every drawn trace is stored
- **VERIFIED BY**: `eval` internal/rpc TestCreateBatchWithoutErasedUsersStoresAll

#### Scenario: Synthetic and gold items take no lock and are kept
- **WHEN** a batch holds synthetic traces, hand gold items and consensus gold items and another user is erased
- **THEN** all of them are stored and no per-user lock is taken for them
- **VERIFIED BY**: `eval` internal/rpc TestCreateBatchKeepsSyntheticAndGold

#### Scenario: Several items of one user take one lock
- **WHEN** 5 drawn traces belong to the same `user_hmac`
- **THEN** the lock is taken once and the order of locks over several users is sorted by `user_hmac`
- **VERIFIED BY**: `eval` internal/store TestCreateBatchLocksDistinctUsersInSortedOrder

#### Scenario: A double of a skipped item is skipped
- **WHEN** a double of an item whose user is erased was drawn
- **THEN** neither the item nor its double is stored
- **VERIFIED BY**: `eval` internal/rpc TestCreateBatchSkipsDoublesOfErasedUsers

#### Scenario: A non-admin cannot create a batch
- **WHEN** a labeller with only `eval.label` calls `CreateBatch`
- **THEN** the call fails PERMISSION_DENIED, no lock is taken and no batch row exists
- **VERIFIED BY**: `eval` internal/rpc TestCreateBatchRequiresAdminBeforeAnyLock

#### Scenario: A store failure while locking stores nothing
- **WHEN** taking a user's lock fails inside the insert transaction
- **THEN** the call fails INTERNAL and neither a batch row nor an item row exists
- **VERIFIED BY**: `eval` internal/store TestCreateBatchLockFailureRollsBack_Postgres

### Requirement: Batches are sampled at random and stratified

`EvalAdminService.CreateBatch(CreateBatchRequest { size, criterion, audience, features, gold_ratio, repeat_ratio,
double_ratio }) → CreateBatchResponse { batch_id }` SHALL draw from the trace snapshot (`eval_trace_snapshots`, tag `assistant`)
the traces matching `audience` (`AUDIENCE_SYNTHETIC`, `AUDIENCE_REAL` or `AUDIENCE_BOTH`), restricted to the requested `features`
(feature ids `price`, `stock`, `returns`, `cod`, `general`; empty list = all five), draw `size` of them at random with equal
quota per stratum (for AUDIENCE_BOTH the quota is taken over the union of the synthetic strata and the real strata; the quota is size divided by the stratum count and a remainder is distributed one item at a time across randomly chosen strata; feature x scenario, scenario ids `one_match`, `many_matches`, `no_match`, `out_of_scope`, from tag
`scenario:<id>`, synthetic traces only; real traces are stratified by feature only), and copy the text of the drawn traces
from Langfuse into `eval_items`, together with the text and expected verdict (`gold_verdict`) of every gold-pool item it may place as a gold control. A trace not yet snapshotted is not eligible. `criterion` names the rubric labelled
(`relevance`, `groundedness`, `safety_scope` or `language_tone`) and fixes the written-back score name `human_<criterion>`. It SHALL
require scope `eval.admin`. Whatever the audience, a batch SHALL be served to principals holding `eval.label` and lacking `eval.admin`
synthetic-only (see eval-blinding). `GetBatchReport(GetBatchReportRequest { batch_id }) → { batch_id, size, ordinary_done,
controls_done, shortfall_double, shortfall_gold }` SHALL require scope `eval.admin`; `size` is the number of ordinary items stored in
the batch (doubles excluded), `ordinary_done` and `controls_done` count answered ordinary and control tasks over all labellers.

#### Scenario: EB-01 A batch draws the requested strata
- **WHEN** an admin calls CreateBatch with size 40, audience AUDIENCE_SYNTHETIC, criterion `relevance` and features `price` and `stock` (8 feature x scenario strata), over a pool of 200 synthetic traces per stratum
- **THEN** the response carries a batch_id, GetBatchReport shows size 40, and the batch holds 5 items in each of the 8 strata, all with distinct trace ids
- **VERIFIED BY**: `contexts/ai/eval/internal/sampling/stratify_test.go` `TestBatchDrawsEqualQuotaPerStratum_EB01`

#### Scenario: EB-27 A size remainder goes to randomly chosen strata
- **WHEN** an admin creates a batch of size 10 over 4 strata with ample pools, 20 times
- **THEN** every batch holds 10 items with 2 or 3 per stratum (two strata with 3, two with 2) and the strata holding 3 are not the same two in all 20 batches
- **VERIFIED BY**: `contexts/ai/eval/internal/sampling/stratify_test.go` `TestRemainderRandomStrata_EB27`

#### Scenario: EB-28 Both-audience quota spans synthetic and real strata
- **WHEN** an admin creates a batch of size 100 with AUDIENCE_BOTH over a pool of 50 synthetic traces (one feature, one scenario) and 50 real traces of that feature, with ample supply
- **THEN** the union holds 2 strata, the batch holds 50 synthetic and 50 real items and GetBatchReport shows size 100
- **VERIFIED BY**: `contexts/ai/eval/internal/sampling/stratify_test.go` `TestAudienceBothQuotaOverUnion_EB28`

#### Scenario: EB-02 Same request twice draws different samples
- **WHEN** an admin creates two batches with identical parameters over a pool of 200 traces for size 20
- **THEN** the two item sets differ in at least one trace id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchTwiceDrawsDifferentSamples_EB02`

#### Scenario: EB-03 A stratum smaller than its quota is reported short
- **WHEN** an admin requests size 160 over 8 strata (quota 20 each) and one stratum holds 8 traces
- **THEN** the batch holds 8 items for that stratum and GetBatchReport shows size 148
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchShortStratumReportedShort_EB03`

#### Scenario: EB-04 Invalid batch parameters are rejected
- **WHEN** an admin calls CreateBatch with size 0, size 501, a gold, repeat or double ratio above 0.5 or below 0, audience AUDIENCE_UNSPECIFIED or an unknown value, an empty or unknown criterion, or an unknown feature id
- **THEN** the call fails INVALID_ARGUMENT and no batch row exists
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchRejectsInvalidParameters_EB04`

#### Scenario: EB-17 Boundary batch parameters are accepted
- **WHEN** an admin calls CreateBatch with size 1, then size 500, each with all three ratios exactly 0.5
- **THEN** both calls succeed and each batch row holds the requested size and ratios
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchBoundaryParametersAccepted_EB17`

#### Scenario: EB-05 Only an admin can create a batch or set control ratios
- **WHEN** a principal with role labeler and scope `eval.label` only, or a buyer with `ai:use` only, calls CreateBatch, once with all ratios 0 and once with ratios 0.1
- **THEN** each of the four calls fails PERMISSION_DENIED and no batch row exists
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchRequiresAdmin_EB05`

#### Scenario: EB-06 Langfuse unavailable fails the build
- **WHEN** Langfuse does not answer within the read timeout while CreateBatch copies the text of the drawn traces
- **THEN** the call fails UNAVAILABLE and no partial batch is stored
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchLangfuseUnavailable_EB06`

#### Scenario: EB-23 A trace not yet snapshotted is not eligible
- **WHEN** Langfuse holds an assistant trace that no poll has snapshotted and an admin creates a batch whose pool would otherwise include it
- **THEN** the trace is not among the batch items; after the next poll a new batch can include it
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestUnsnapshottedTraceIneligible_EB23`

#### Scenario: EB-24 A 500-item batch builds within the limit
- **WHEN** an admin creates a batch of size 500 over a pool of 5000 snapshotted traces
- **THEN** the call returns within 30 s
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_bench_test.go` `TestCreateBatch500Within30s_EB24`

#### Scenario: EB-21 GetBatchReport needs eval.admin and a known batch
- **WHEN** a labeler calls GetBatchReport, and an admin calls it with an unknown batch_id
- **THEN** the first call fails PERMISSION_DENIED and the second fails NOT_FOUND
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestGetBatchReportAuthzAndUnknownBatch_EB21`

### Requirement: Each labeller gets an individually shuffled queue

`NextTask` SHALL serve the caller's queue for the OLDEST batch (by creation time) that still has unanswered tasks for the caller. The first time the caller reaches a batch, the service SHALL build that labeller's queue from the
batch items allowed for the labeller's audience in an independently random order (plus controls, see eval-controls), and `NextTask` SHALL return the
first unanswered task of that queue as `NextTaskResponse { optional BlindTask task; int32 remaining }` with an opaque
`task_id`; `remaining` is the number of unanswered tasks left in that batch's queue only, including the one returned. When no batch qualifies, the response is OK with `task` absent and `remaining` 0. A caller whose principal user id is empty SHALL get NOT_FOUND and never matches synthetic traces or any queue.

#### Scenario: EB-07 Two labellers see different orders
- **WHEN** two labelers each fetch and submit all 20 tasks of the same batch
- **THEN** the sequences of trace ids differ between the two labelers (orders are not identical)
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestTwoLabelersSeeDifferentOrders_EB07`

#### Scenario: EB-08 NextTask returns the same task until it is answered
- **WHEN** a labeler calls NextTask twice without submitting
- **THEN** both responses carry the same task_id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestNextTaskStableUntilAnswered_EB08`

#### Scenario: EB-09 An exhausted queue returns no task
- **WHEN** a labeler has answered every task of the queue and calls NextTask
- **THEN** the response is OK, `task` is absent and `remaining` is 0
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestExhaustedQueueReturnsNoTask_EB09`

#### Scenario: EB-18 Remaining counts down
- **WHEN** a labeler with a 20-task queue calls NextTask, submits, and calls NextTask again
- **THEN** the first response has `remaining` 20 and the second 19
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestRemainingCountsDown_EB18`

#### Scenario: EB-10 NextTask without scope is denied
- **WHEN** a principal without scope `eval.label` calls NextTask
- **THEN** the call fails PERMISSION_DENIED
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestNextTaskRequiresLabelScope_EB10`

#### Scenario: EB-25 The oldest batch drains first
- **WHEN** a labeler has unanswered tasks in batch A (10 tasks, created first) and batch B (6 tasks, created later) and calls NextTask repeatedly, submitting each task
- **THEN** the first 10 tasks all come from batch A with `remaining` counting down 10 to 1 (B not included), the 11th call builds B's queue and returns `remaining` 6, and after 16 submits NextTask returns OK, no task, `remaining` 0
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestOldestBatchDrainsFirst_EB25`

#### Scenario: EB-26 An empty user id is not found
- **WHEN** NextTask is called by a principal that holds `eval.label` but has an empty user id
- **THEN** the call fails NOT_FOUND and no queue is built
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestEmptyUserIDNotFound`

#### Scenario: EB-11 NextTask latency
- **WHEN** 50 labelers call NextTask concurrently against a 1000-item queue
- **THEN** the measured p95 latency is at most 200 ms
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/submitlabel_test.go` `TestNextTaskP95_EB11`

### Requirement: A label records one verdict per task

`LabelingService.SubmitLabel(SubmitLabelRequest { task_id, verdict, critique, edited_answer }) → SubmitLabelResponse {}` (empty) SHALL
require scope `eval.label` and store verdict (`VERDICT_PASS` or `VERDICT_FAIL`), critique (required when FAIL, at most 2000 Unicode
code points) and optional edited answer (at most 8000 code points) for a task owned by the caller, once, with mode `blind` for batch
tasks and the labeller's weight resolved at read time.

#### Scenario: EB-12 Submit counts the label
- **WHEN** a labeler submits FAIL with critique "wrong price" and an edited answer for its current task
- **THEN** the response is empty, GetBatchReport shows ordinary_done 1 (or controls_done 1 for a control task) and the next NextTask returns a different task
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `Submit counts the label`

#### Scenario: EB-20 The stored label holds the submitted fields
- **WHEN** a labeler submits FAIL with critique "wrong price" and an edited answer for a batch task
- **THEN** `eval_labels` holds one row with verdict FAIL, that critique, that edited answer, mode `blind` and source `batch`
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/submitlabel_test.go` `TestSubmitStoresFields_EB20`

#### Scenario: EB-13 Unspecified verdict or oversize text is rejected
- **WHEN** a labeler submits VERDICT_UNSPECIFIED, FAIL with an empty critique, a critique of 2001 code points or an edited answer of 8001 code points
- **THEN** the call fails INVALID_ARGUMENT and the task stays unanswered
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `Invalid submissions are rejected`

#### Scenario: EB-14 Boundary text sizes are accepted in code points
- **WHEN** a labeler submits FAIL with a critique of exactly 2000 code points and an edited answer of exactly 8000 code points (both built from 3-byte characters such as "ầ"), and PASS with an empty critique
- **THEN** all calls succeed and the stored lengths are 2000 and 8000 code points
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `Boundary text sizes are accepted`

#### Scenario: EB-15 A second submit for the same task is rejected
- **WHEN** a labeler submits twice for the same task_id
- **THEN** the second call fails ALREADY_EXISTS and the first label is unchanged
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `Second submit is rejected`

#### Scenario: EB-16 Another labeller's task is not found
- **WHEN** labeler B submits for a task_id that belongs to labeler A's queue
- **THEN** the call fails NOT_FOUND and no label is stored
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `Another labeller's task is not found`

#### Scenario: EB-19 SubmitLabel needs eval.label
- **WHEN** a buyer principal with `ai:use` only, and a call without a principal, submit a label for a valid task_id
- **THEN** the first call fails PERMISSION_DENIED, the second fails UNAUTHENTICATED and no label is stored
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/eval/labeling_submit.feature` `SubmitLabel requires eval.label`

#### Scenario: EB-22 SubmitLabel latency
- **WHEN** 50 labelers submit concurrently with Langfuse unavailable
- **THEN** the measured p95 latency is at most 300 ms
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/submitlabel_test.go` `TestSubmitLabelP95_EB22`
