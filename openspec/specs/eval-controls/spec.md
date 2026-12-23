# eval-controls Specification

## Purpose
How the quality of human labels is measured: hidden gold, repeat and double tasks in every queue, the reliability figures
computed from them, and the zero weight of a labeller below the thresholds.

## Requirements

### Requirement: Hidden controls are mixed in at random positions

When a labeller's queue is built, the service SHALL add three kinds of control task to the ordinary tasks, each count equal to
round(ratio x ordinary tasks) (half rounds up; ordinary tasks = the batch's ordinary items allowed for that labeller), at uniformly
random positions:
- gold: an item from the gold pool (synthetic traces only) not already among the labeller's ordinary tasks. The gold pool is the union of (a) hand-written
  items (`contexts/ai/langfuse-setup/datasets/gold/*.jsonl`) whose trace carries metadata `gold_verdict` (written by the runner for hand-written gold items
  only; ignored on a trace without tag `synthetic`; one verdict per gold line, taken per the criterion field of the gold file, and applied as the expected verdict of the batch's criterion), (b) consensus items: items on which at least 2 labellers with weight 1 gave a label for the criterion and
  every weight-1 label agrees (labels of mode `blind` on batch tasks), the agreed verdict being the expected one. There is no admin promotion: gold is the hand-written set plus consensus only.
  Generator items carry no expected verdict and are gold only through (b). `CreateBatch` copies the text and the expected verdict (`gold_verdict`) of every
  gold-pool item it may place into `eval_items`, and queue building reads only `eval_items` (the expected verdict lives there, not in the trace snapshot).
- repeat: a second task, with a new task id, on an ordinary item already in the queue, placed at least 10 positions after the original;
  a repeat that cannot be placed that late is dropped.
- double: round(double_ratio x batch size) items (half rounds up) fixed at batch creation (drawn from the batch's synthetic pool, extra to the ordinary items; a batch of audience real has an empty synthetic pool and so no doubles), identical for every labeller; every
  labeller who builds a queue gets all of them, each once.

`GetBatchReport.shortfall_gold` SHALL be 0 until a queue is built for the batch, then the requested gold count minus the gold tasks placed (largest value over the queues built);
`shortfall_double` SHALL be the number of double items present in fewer than two labellers' queues (so a batch with one labeller reports all of them).
Only scope `eval.admin` creates batches and sets ratios (see eval-batches EB-05).

#### Scenario: EC-01 Ratios are honoured
- **WHEN** a batch has size 100 with gold 0.1, repeat 0.1 and double 0.1, the gold pool holds 30 items, and one labeler builds its queue
- **THEN** the first NextTask reports `remaining` 130 (100 ordinary, 10 gold, 10 repeat, 10 double) and after draining GetBatchReport shows ordinary_done 100, controls_done 30
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/doubles_test.go` `TestRatiosAreHonoured_EC01`, `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchKeepsSyntheticAndGold`

#### Scenario: EC-24 Control counts are rounded half up
- **WHEN** a queue has 25 ordinary tasks with ratio 0.1 and another has 7 ordinary tasks with ratio 0.5
- **THEN** the first holds 3 tasks of the kind and the second holds 4 (before repeat placement)
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestControlCountRounding_EC24`

#### Scenario: EC-02 Positions are random
- **WHEN** 20 queues are built with the same ratios
- **THEN** the positions of the gold tasks are not the same in every queue and not all in the first or last quarter
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestControlPositionsRandom_EC02`

#### Scenario: EC-03 A repeat never follows its original closely
- **WHEN** a repeat task is placed in a queue of 60 ordinary tasks
- **THEN** its position is at least 10 positions after the original task's position
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestRepeatGap_EC03`

#### Scenario: EC-18 A repeat that cannot be placed 10 positions later is dropped
- **WHEN** a queue holds 8 ordinary tasks and repeat ratio 0.5
- **THEN** the queue holds no repeat task and holds 8 tasks
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestRepeatDroppedWhenNoRoom_EC18`

#### Scenario: EC-04 A missing gold pool shrinks controls and is reported
- **WHEN** the gold ratio asks for 10 items, 4 synthetic items carry a hand-written `gold_verdict`, 20 generator items carry none and no consensus gold exists
- **THEN** the queue holds 4 gold tasks and GetBatchReport shows shortfall_gold 6
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/doubles_test.go` `TestMissingGoldPoolShrinksControlsAndIsReported_EC04`, `contexts/ai/eval/internal/rpc/createbatch_test.go` `TestCreateBatchKeepsSyntheticAndGold`

#### Scenario: EC-17 A real trace is never a gold item
- **WHEN** a real trace carries metadata `gold_verdict` or has two agreeing weight-1 labels from admins
- **THEN** it is not eligible as a gold item and the gold shortfall counts it as missing
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestGoldSyntheticOnly_EC17`

#### Scenario: EC-20 Consensus makes an item gold
- **WHEN** item A has FAIL labels from two weight-1 labellers, item B has one weight-1 FAIL label, item C has a weight-1 PASS and a weight-1 FAIL, and item D has two agreeing labels where one labeller has weight 0
- **THEN** only item A is in the gold pool, with expected verdict FAIL
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/gold_test.go` `TestConsensusGold_EC20`

#### Scenario: EC-05 A double item reaches two different labellers
- **WHEN** two labelers build queues for a batch with double ratio 0.2 over 50 ordinary items
- **THEN** each of the 10 double items appears once in both queues and GetBatchReport shows shortfall_double 0
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/doubles_test.go` `TestTwoLabelersEachGetAllDoublesOnce_EC05`

#### Scenario: EC-25 A real-only batch has no doubles
- **WHEN** an admin creates a batch with audience real, double ratio 0.2 and size 50, and builds a queue
- **THEN** the queue holds no double task and GetBatchReport shows shortfall_double 0
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestRealOnlyBatchHasNoDoubles_EC25`

#### Scenario: EC-26 Shortfall gold is 0 before any queue is built
- **WHEN** an admin creates a batch with gold ratio 0.1 and size 100 over a gold pool of 4 items and no labeller has built a queue
- **THEN** GetBatchReport shows shortfall_gold 0; after a labeller builds a queue it shows 6
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestShortfallGoldZeroBeforeQueue_EC26`

#### Scenario: EC-27 A hand-written verdict applies to the batch criterion
- **WHEN** a hand-written gold line carries one verdict and a labeller answers it in a batch with criterion `groundedness`
- **THEN** the gold answer is scored against that single verdict for `groundedness`, and `eval_items` holds exactly one expected verdict for the item
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/gold_test.go` `TestGoldVerdictPerBatchCriterion_EC27`

#### Scenario: EC-22 Double items are fixed at batch creation
- **WHEN** labeller A builds a queue, and labeller B builds a queue an hour later for the same batch
- **THEN** both queues hold the same set of double items
- **VERIFIED BY**: `contexts/ai/eval/internal/queue/controls_test.go` `TestDoublesFixedAtCreation_EC22`

#### Scenario: EC-19 A single labeller reports the double shortfall
- **WHEN** only one labeller has built a queue for a batch with double ratio 0.2 over 50 ordinary items
- **THEN** that queue holds 10 double tasks and GetBatchReport shows shortfall_double 10
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/doubles_test.go` `TestSingleLabelerReportsDoubleShortfall_EC19`

### Requirement: Labeller reliability is computed from controls

`EvalAdminService.ListLabelerStats(ListLabelerStatsRequest { page_size, page_token }) → { repeated LabelerStat stats, next_page_token }`
SHALL require scope `eval.admin` and return per labeller `LabelerStat { labeler_pseudonym, gold_accuracy, self_consistency, kappa,
control_samples, weight }` and no username, email or user id. gold_accuracy = correct gold answers / gold answers,
self_consistency = equal verdicts / repeat pairs, kappa = the lowest pairwise Cohen's kappa against another labeller over shared items, `control_samples`
= gold answers + repeat pairs + shared double items, `weight` = 1 or 0. A metric with no sample is unset. Page size is at most 100.

#### Scenario: EC-07 Gold accuracy is computed
- **WHEN** a labeller answers 10 gold tasks and 8 match the expected verdict
- **THEN** ListLabelerStats shows gold_accuracy 0.8 and control_samples 10
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/reliability_test.go` `TestGoldAccuracyIsComputed_EC07`

#### Scenario: EC-08 Self-consistency is computed
- **WHEN** a labeller answers 5 repeat pairs and 4 pairs have equal verdicts
- **THEN** ListLabelerStats shows self_consistency 0.8 and control_samples 5
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/reliability_test.go` `TestSelfConsistencyIsComputed_EC08`, `contexts/ai/eval/internal/queue/controls_test.go` `TestRepeatGap_EC03`

#### Scenario: EC-09 Cohen's kappa matches the formula
- **WHEN** two labellers answer 20 shared items with a 2x2 table pass/pass 8, pass/fail 2, fail/pass 2, fail/fail 8
- **THEN** the kappa of the pair is 0.6
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/kappa_test.go` `TestCohenKappa_EC09`

#### Scenario: EC-10 Undefined kappa is unset, not an error
- **WHEN** both labellers gave only PASS on the shared items, or fewer than 5 shared items exist
- **THEN** kappa is unset and the call succeeds
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/kappa_test.go` `TestKappaUndefined_EC10`

#### Scenario: EC-11 A labeler cannot read reliability
- **WHEN** a principal with scope `eval.label` and without scope `eval.admin` calls ListLabelerStats
- **THEN** the call fails PERMISSION_DENIED
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/reliability_test.go` `TestLabelerCannotReadStats_EC11`

#### Scenario: EC-23 Stats page and expose only the pinned fields
- **WHEN** three labellers have stats and an admin lists with page_size 2, follows next_page_token, and also requests page_size 101
- **THEN** the pages hold 2 and 1 stats, the last next_page_token is empty, each stat has exactly the six pinned fields with the pseudonym as the only identifier, and page_size 101 fails INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/reliability_test.go` `TestStatsPageAndHideIdentity_EC23`

### Requirement: A labeller below threshold keeps labelling at weight 0

A labeller whose gold accuracy is below `EVAL_MIN_GOLD_ACCURACY` (default 0.8), self-consistency below
`EVAL_MIN_SELF_CONSISTENCY` (default 0.8) or any kappa below `EVAL_MIN_KAPPA` (default 0.4) (each only once its
own sample reaches `EVAL_MIN_CONTROL_SAMPLES`, default 5) SHALL have label weight 0 in every aggregate; their `NextTask` and `SubmitLabel` SHALL
behave unchanged. A labeller below the minimum sample keeps weight 1 (provisional: weight 1 with control_samples under the minimum).

#### Scenario: EC-12 A weak labeller keeps receiving tasks
- **WHEN** a labeller with gold accuracy 0.5 over 10 gold answers calls NextTask and SubmitLabel
- **THEN** both calls succeed and ListLabelerStats shows weight 0
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/reliability_test.go` `TestWeakLabelerKeepsReceivingTasks_EC12`

#### Scenario: EC-13 Weight 0 labels do not count in aggregates
- **WHEN** a weight-0 labeller marks an item FAIL and a weight-1 labeller marks it PASS
- **THEN** the consensus for that item is PASS
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/weight_test.go` `TestWeightZeroExcluded_EC13`

#### Scenario: EC-14 Threshold boundary
- **WHEN** defaults are in force and gold accuracy equals exactly 0.8 over 10 gold answers, then 0.7 over 10
- **THEN** the weight is 1 for 0.8 and 0 for 0.7
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/weight_test.go` `TestThresholdBoundary_EC14`

#### Scenario: EC-15 Few control answers stay provisional
- **WHEN** a labeller has 4 gold answers all wrong and the default minimum sample is 5
- **THEN** ListLabelerStats shows weight 1 and control_samples 4
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/weight_test.go` `TestProvisional_EC15`

#### Scenario: EC-16 A recovered labeller regains weight
- **WHEN** a weight-0 labeller answers further gold tasks until accuracy reaches the threshold
- **THEN** the weight returns to 1 for earlier and later labels alike
- **VERIFIED BY**: `contexts/ai/eval/internal/reliability/weight_test.go` `TestWeightRecovers_EC16`
