## ADDED Requirements

### Requirement: A referrer without a code row never blocks reward processing

team-referral SHALL treat a referrer whose `referral_codes` row does not exist as an erased referrer. For `OrderCompleted` it SHALL record the processed event id and the buyer's first completed-order time, SHALL create no reward and SHALL leave the referral row unchanged, and SHALL return success. For `ReturnRequested` it SHALL change nothing and return success. The sweeper SHALL, for a due or not due `PENDING` reward whose referrer has no code row, set that reward to `VOID` in a transaction and SHALL NOT log a sweep failure for it, so rewards left `PENDING` by an erasure that ran before this change are cleaned up. None of these paths SHALL return `ErrCodeNotFound` to the consumer or the sweeper loop. A reward of a referrer that still has a code row SHALL be processed as before.

#### Scenario: An order of an erased referrer's referee creates no reward and no retry
- **GIVEN** the referrer of an `ATTRIBUTED` referral was erased (no code row)
- **WHEN** `OrderCompleted` for the referee is consumed
- **THEN** no reward is created, the referral stays `ATTRIBUTED`, the buyer's completed-order fact is stored, the handler returns success, and nothing is written to the DLQ
- **VERIFIED BY**: team-referral/internal/consumer TestOrderCompletedForErasedReferrerIsNoOp

#### Scenario: A return for an erased referrer's reward is a no-op
- **GIVEN** a `RELEASED` reward whose referrer has no code row
- **WHEN** `ReturnRequested` for its order is consumed
- **THEN** the reward stays `RELEASED`, the handler returns success and nothing is written to the DLQ
- **VERIFIED BY**: team-referral/internal/consumer TestReturnRequestedForErasedReferrerIsNoOp

#### Scenario: The sweeper voids a legacy pending reward of an erased referrer
- **GIVEN** a due `PENDING` reward whose referrer has no code row, and a due `PENDING` reward of another referrer with a code row
- **WHEN** a sweep runs
- **THEN** the first reward is `VOID` with no outbox row, the second is `RELEASED`, and the sweep logs no failure
- **VERIFIED BY**: team-referral/internal/referral TestSweepVoidsRewardOfErasedReferrer

#### Scenario: A sweep of an erased referrer's reward does not repeat
- **GIVEN** the sweeper voided a reward of an erased referrer
- **WHEN** the next sweep runs
- **THEN** that reward is not selected again and no error is logged
- **VERIFIED BY**: team-referral/internal/store TestVoidedRewardOfErasedReferrerIsNotReselected

#### Scenario: A referrer with a code row is processed as before
- **GIVEN** a referrer with a code row and a due `PENDING` reward
- **WHEN** a sweep runs
- **THEN** the reward is released exactly as in the existing sweeper requirement
- **VERIFIED BY**: team-referral/internal/referral TestSweepReleasesDueReward
