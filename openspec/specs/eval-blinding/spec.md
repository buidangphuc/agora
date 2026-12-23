# eval-blinding Specification

## Purpose
What a labeller may see. The task view hides everything that could bias a verdict (judge scores, source, arm, control kind),
and contracted labellers reach synthetic traces only.

## Requirements

### Requirement: The task view is blind

`NextTask` SHALL return only `remaining` and a `BlindTask` holding `task_id`, `question`, `answer`, `cards` (each `platform.eval.v1.Card
{ title, price, currency, image_url }`) and `context` (at most 16 KiB; longer context is truncated at snapshot time; empty when the trace has no `metadata.context`,
which team-ai does not export: the grounding facts travel in `cards`). The service SHALL NOT include
the judge verdict or critique, the source of the item (batch, guard tag, sample, gold, repeat, double), the A/B arm,
the model or prompt version, the trace id, the HMAC user id or the control kind in any response field, error text or
log line reachable by the labeller.

#### Scenario: EL-01 The response carries only the blind fields
- **WHEN** a labeler calls NextTask for an item that has a judge verdict FAIL, arm "B", model "model-zz9" and tag guard_fail
- **THEN** the decoded response has exactly the fields `task` and `remaining`, the task has exactly `task_id`, `question`, `answer`, `cards`, `context`, each card has exactly `title`, `price`, `currency`, `image_url`, and the serialized bytes contain none of "guard_fail", "arm:B", "model-zz9" or the trace id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestResponseCarriesOnlyBlindFields_EL01`

#### Scenario: EL-02 Controls look like ordinary tasks
- **WHEN** a labeler fetches tasks of a gold, a repeat, a double-assigned and an ordinary item
- **THEN** the four responses have identical field sets and task_ids are random UUIDs with no shared prefix
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestControlsLookLikeOrdinaryTasks_EL02`, `contexts/ai/eval/internal/rpc/doubles_test.go` `TestMissingGoldPoolShrinksControlsAndIsReported_EC04`

#### Scenario: EL-09 An unauthenticated call is denied
- **WHEN** NextTask is called without a principal
- **THEN** the call fails UNAUTHENTICATED and returns no task fields
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestUnauthenticatedNextTaskDenied_EL09`

#### Scenario: EL-03 Error responses leak no source
- **WHEN** a labeler submits for an unknown task_id
- **THEN** the error message equals "task not found" and holds no batch, trace or arm information
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestErrorMessageLeaksNothing_EL03`

### Requirement: A labeler reaches synthetic traces only

For a principal holding scope `eval.label` and lacking scope `eval.admin`, the service SHALL build queues, serve tasks and
accept labels only for items tagged `synthetic`, whatever the batch audience, with the filter applied in the store
query. The tag SHALL be taken as set by team-ai (which sets it only when the forwarded principal has type `service` and id
`service-eval-synth`); `eval` SHALL NOT derive it from client input or trace metadata.

#### Scenario: EL-04 A labeler queue never holds a real trace
- **WHEN** a batch of size 100 with audience both over a pool of 50 synthetic traces (one feature, one scenario) and 50 real traces of that feature, all three ratios 0, is built and a labeler drains its queue
- **THEN** exactly 50 tasks are served and every one maps to a synthetic item
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestLabelerQueueNeverHoldsRealTrace_EL04`, `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestRealOnlyBatchEmptyForLabeler_EL06`

#### Scenario: EL-05 A real task id is not found for a labeler
- **WHEN** a labeler submits for a task_id that belongs to an admin's queue over a real trace
- **THEN** the call fails NOT_FOUND
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestRealTaskIDNotFoundForLabeler_EL05`

#### Scenario: EL-06 A real-only batch is empty for a labeler
- **WHEN** an admin creates a batch with audience real and a labeler fetches NextTask
- **THEN** the response is OK, `task` is absent and `remaining` is 0
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestRealOnlyBatchEmptyForLabeler_EL06`

#### Scenario: EL-07 Admins receive real and synthetic items
- **WHEN** an admin with scope `eval.admin` and `eval.label` drains a batch of audience both
- **THEN** the served tasks include both real and synthetic items
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestAdminDrainsRealAndSynthetic_EL07`

#### Scenario: EL-10 An audience-both batch is synthetic-only for a labeler
- **WHEN** an admin creates a batch of size 100 with AUDIENCE_BOTH over a pool of 50 synthetic traces (one feature, one scenario) and 50 real traces of that feature and a labeler drains it
- **THEN** exactly the 50 synthetic items are served and the admin-built queue of the same batch still holds the 50 real items
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestAudienceBothBatchIsSyntheticOnlyForLabeler_EL10`, `contexts/ai/eval/internal/rpc/nexttask_test.go` `TestAdminDrainsRealAndSynthetic_EL07`

#### Scenario: EL-11 A trace without metadata context is labelled from its cards
- **WHEN** an admin creates a batch over two synthetic traces whose metadata has no `context` and whose output carries `{answer, cards}`
- **THEN** CreateBatch succeeds, both items are copied with an empty context and the trace's cards, and no error is raised
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchTraceWithoutContextCopiesEmptyContext`, `contexts/ai/eval/internal/langfuse/client_test.go` `TestListTracesPagesAndMapsFields_ES01`

#### Scenario: EL-08 A trace is synthetic only when tagged by team-ai
- **WHEN** Langfuse holds a trace tagged assistant without tag synthetic whose metadata claims synthetic
- **THEN** the item is stored with synthetic false and is never served to a labeler
- **VERIFIED BY**: `contexts/ai/eval/internal/sampling/audience_test.go` `TestSyntheticOnlyFromTag_EL08`
