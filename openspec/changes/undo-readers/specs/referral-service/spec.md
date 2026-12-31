## ADDED Requirements

### Requirement: An order returned in full voids the reward

`referral` SHALL consume `order.events` `platform.order.v1.OrderReturnsClosed`, which `order` sends once when an order can no longer be returned, and SHALL store the order with its closing time and `all_goods_undone`. When a reward linked to the order id is `PENDING` or `HELD` and all goods were undone, it SHALL set the reward to `VOID` and its referral back to `ATTRIBUTED` in one transaction, so a later `OrderCompleted` of the same invitee can qualify again. When not all goods were undone, it SHALL mark the reward with the closing time, which frees it for release. A request, a rejection or a partial return SHALL NOT void a reward. An event for an order with no reward, or whose reward is already `RELEASED` or `VOID`, SHALL change no reward. A void and a release of the same reward SHALL never both succeed: a release SHALL be conditional on the current status `PENDING` and on the mark, and a void on `PENDING` or `HELD`.

#### Scenario: A return voids a pending reward
- **WHEN** `OrderReturnsClosed` for order `o1` with `all_goods_undone` is consumed while its reward is `PENDING`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED`, and `alice`'s `pending_xu` is 0
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAnOrderReturnedInFullVoidsItsReward`

#### Scenario: A partial return keeps the reward
- **WHEN** `OrderReturnsClosed` for order `o1` without `all_goods_undone` is consumed, and nothing was consumed for the return requests before it
- **THEN** the reward is `PENDING` with the closing time and is released by the next sweep
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAPartialReturnKeepsTheReward`

#### Scenario: The next order qualifies again after a void
- **WHEN** the reward of `o1` was voided and `OrderCompleted` for a new order `o3` of `bob` is consumed, while an order `o2` was completed before the void
- **THEN** a new `PENDING` reward exists for `o3` and none for `o2`, and the referral is `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/consumer_test.go` `TestRequalifyAfterVoid`

#### Scenario: A return after release changes nothing
- **WHEN** `OrderReturnsClosed` for order `o1` is delivered again after its reward was `RELEASED`
- **THEN** the reward stays `RELEASED` and `alice`'s `released_xu` is unchanged
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingAfterTheReleaseIsIgnored`

#### Scenario: A return for an unrelated order is ignored
- **WHEN** `OrderReturnsClosed` is consumed for an order that has no reward
- **THEN** the order is stored as closed, no reward changes and no event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingWithoutARewardIsRemembered`

#### Scenario: A completion that comes after the closing
- **WHEN** the `OrderCompleted` of an order was parked and is sent again after its `OrderReturnsClosed`, once with `all_goods_undone` and once without, also when both events are handled at the same time
- **THEN** the first order gets no reward and its referral stays `ATTRIBUTED`, and the reward of the second is freed at once
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestACompletionAfterTheClosingIsNotStuck`

#### Scenario: A release and a void racing on one reward end in exactly one state
- **WHEN** the sweeper release and an `OrderReturnsClosed` with `all_goods_undone` for the same reward run concurrently
- **THEN** the reward ends `VOID` with no `ReferralRewardReleased` outbox row, because it had no mark to be released
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestReleaseAndVoidAreMutuallyExclusive`

#### Scenario: Referral review: A return ends a held reward
- **WHEN** `OrderReturnsClosed` with `all_goods_undone` for order `o1` is consumed while its reward is `HELD`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED` and the next completed order of the invitee creates a new reward
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReturnEndsAHeldReward`

#### Scenario: Referral: The order returned in full in the browser stack
- **WHEN** the first order of an invitee is returned in full and settled, and he completes another one after the closing
- **THEN** the inviter lists one PENDING reward, that of the second order
- **VERIFIED BY**: `e2e/tests/e2e/features/referral/referral_reward.feature` `A return before release voids the reward and the next order qualifies`

## MODIFIED Requirements

### Requirement: A sweeper releases due rewards under daily and lifetime caps

Every `REFERRAL_RELEASE_SWEEP_INTERVAL` `referral` SHALL select `PENDING` rewards whose order is marked as closed (see "An order returned in full voids the reward"), oldest closing first, and for each one in a transaction that locks the inviter's code row it SHALL first hold a reward with a review signal (see "A suspicious reward is held") and otherwise release the reward when the inviter has fewer than `REFERRAL_DAILY_CAP` rewards whose `released_at` falls on the current calendar day in `REFERRAL_CAP_TIMEZONE`, and, as defence in depth (it matters only when `REFERRAL_LIFETIME_CAP` is lowered by configuration after rewards were created, since qualify time already enforces the cap), fewer than `REFERRAL_LIFETIME_CAP` `RELEASED` rewards. Releasing SHALL set the reward to `RELEASED` with `released_at = now`, the referral to `REWARDED`, and write an outbox row `ReferralRewardReleased{reward_id, referrer_id, referee_id, amount_xu, released_at}`. A due reward whose inviter is at the daily cap SHALL stay `PENDING` and be retried on the next sweep until the day changes. The reward amount SHALL be released in xu as stored and never converted. Several sweeper instances SHALL be safe: a reward is released at most once.

#### Scenario: A due reward is released and announced
- **WHEN** the order of a `PENDING` reward of 10000 was closed 10 seconds ago and a sweep runs
- **THEN** the reward is `RELEASED` with `released_at` set, the referral is `REWARDED`, `released_xu` of the inviter is 10000, and `referral.events` carries one `ReferralRewardReleased` with `amount_xu` 10000
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepReleasesDueReward`

#### Scenario: A reward whose window has not ended stays pending
- **WHEN** a sweep runs for a `PENDING` reward whose window has not ended, and for one whose `release_at` passed an hour ago and whose order is not closed, because a return is open
- **THEN** both stay `PENDING`, no outbox row is written, and each is released once its order is closed
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepKeepsTheRewardOfAnOpenOrder`

#### Scenario: The daily cap defers the sixth release to the next day
- **WHEN** an inviter has 6 due `PENDING` rewards, `REFERRAL_DAILY_CAP=5`, and a sweep runs, then a sweep runs after midnight in `Asia/Ho_Chi_Minh`
- **THEN** after the first sweep 5 are `RELEASED` and 1 is `PENDING`, and after the second sweep the sixth is `RELEASED`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepDailyCapDefersToNextDay`

#### Scenario: The day boundary follows the configured timezone
- **WHEN** 5 rewards were released at 16:59 UTC (23:59 in `Asia/Ho_Chi_Minh`) and a sixth is due at 17:01 UTC (00:01 the next day there)
- **THEN** the sixth is released at the 17:01 UTC sweep
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestDailyCapUsesConfiguredTimezone`

#### Scenario: A lowered lifetime cap stops releases
- **WHEN** an inviter has 3 `RELEASED` rewards and a due `PENDING` reward, and the service now runs with `REFERRAL_LIFETIME_CAP=3`
- **THEN** the sweep releases nothing for that inviter
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepLifetimeCap`

#### Scenario: Two sweepers release a reward once
- **WHEN** two sweeps run concurrently over one due reward
- **THEN** exactly one `ReferralRewardReleased` outbox row exists for it
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestConcurrentSweepReleasesOnce`

#### Scenario: A failed release leaves the reward pending
- **WHEN** the outbox insert fails while the sweeper releases a due reward
- **THEN** the transaction rolls back, the reward stays `PENDING`, the referral stays `QUALIFIED`, and the next sweep retries it
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestReleaseRollsBackWithOutbox`

#### Scenario: A sweep releases within twice the interval
- **WHEN** the stack runs with `REFERRAL_RELEASE_SWEEP_INTERVAL=1s` and `RETURN_WINDOW=3s`, and the first order of an invitee completes and is closed
- **THEN** the inviter's reward is `RELEASED` within 2 seconds of the closing and `released_xu` shows 10000 through `GetMyReferral`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral/sweeper_test.go` `TestSweepReleasesDueReward`, `TestSweepKeepsTheRewardOfAnOpenOrder`; `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestConcurrentSweepReleasesOnce`; `contexts/growth/referral/internal/app/reward_release_test.go` `TestAppReleasesADueRewardWithinTwiceTheInterval`

#### Scenario: The sweep can use its index
- **WHEN** the query of the sweep is explained with a generic plan
- **THEN** it uses `idx_referral_rewards_status_closed`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/index_plan_pg_test.go` `TestTheReleaseSweepCanUseItsIndexInAGenericPlan`

### Requirement: The first completed order of an invitee creates a pending reward

`referral` SHALL consume `order.events` `platform.order.v1.OrderCompleted`. For every event it SHALL record in one transaction the processed event id and the buyer's first completed-order time. When the buyer's referral is `ATTRIBUTED` and the inviter has fewer than `REFERRAL_LIFETIME_CAP` rewards in status `PENDING` or `RELEASED`, it SHALL create one reward with status `PENDING`, amount `REFERRAL_REWARD_XU`, reason `invitee_first_order`, the order id, and `release_at` equal to `return_window_ends_at` (the earliest date, for display), and set the referral to `QUALIFIED` in that transaction. When the inviter is at the lifetime cap it SHALL create no reward and set the referral to `CAPPED`. An `OrderCompleted` for a buyer with no referral, or whose referral is not `ATTRIBUTED`, SHALL change nothing but the recorded completed-order fact. When the order is already stored as closed, the reward SHALL carry the closing time, and with all goods undone no reward SHALL be created. The order id SHALL be unique across rewards. The check and the insert SHALL run while the inviter's code row is locked `FOR UPDATE`.

#### Scenario: The first order creates a pending reward
- **WHEN** `OrderCompleted{buyer: bob, order: o1, return_window_ends_at: T}` is consumed for an `ATTRIBUTED` referral of `alice`
- **THEN** one reward exists for `alice` with status `PENDING`, amount 10000, order `o1` and `release_at` `T`, the referral is `QUALIFIED`, and `alice`'s `pending_xu` is 10000 and `released_xu` 0
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedCreatesPendingReward`

#### Scenario: A buyer with no referral is ignored
- **WHEN** `OrderCompleted` is consumed for a buyer with no referral row
- **THEN** no reward and no outbox row are written and the buyer's completed-order fact is stored
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedWithoutReferral`

#### Scenario: A second order of a qualified invitee creates nothing
- **WHEN** `OrderCompleted` for order `o2` is consumed after `bob`'s referral is `QUALIFIED` for order `o1`
- **THEN** `alice` still has exactly one reward
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestSecondOrderDoesNotCreateSecondReward`

#### Scenario: A redelivered order event creates one reward
- **WHEN** the same `OrderCompleted` event id is delivered twice, and separately a different event id carries the same order id
- **THEN** exactly one reward exists for that order in both cases
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedRedelivery`

#### Scenario: A capped inviter gets no pending reward
- **WHEN** `OrderCompleted` is consumed for the invitee of an inviter with 50 non-void rewards and `REFERRAL_LIFETIME_CAP=50`
- **THEN** no reward is created and the referral status is `CAPPED`
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestOrderCompletedAtLifetimeCap`

#### Scenario: Concurrent completions cannot exceed the lifetime cap
- **WHEN** two invitees of one inviter with 49 non-void rewards complete orders concurrently with `REFERRAL_LIFETIME_CAP=50`
- **THEN** exactly one reward is created and the other referral is `CAPPED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestLifetimeCapHoldsUnderConcurrency`

### Requirement: A referrer without a code row never blocks reward processing

`referral` SHALL treat a referrer whose `referral_codes` row does not exist as an erased referrer. For `OrderCompleted` it SHALL record the processed event id and the buyer's first completed-order time, SHALL create no reward and SHALL leave the referral row unchanged, and SHALL return success. For `OrderReturnsClosed` it SHALL store the closed order, change no reward and return success. The sweeper SHALL, for a due or not due `PENDING` reward whose referrer has no code row, set that reward to `VOID` in a transaction and SHALL NOT log a sweep failure for it, so rewards left `PENDING` by an erasure that ran before this change are cleaned up. None of these paths SHALL return `ErrCodeNotFound` to the consumer or the sweeper loop. A reward of a referrer that still has a code row SHALL be processed as before.

#### Scenario: An order of an erased referrer's referee creates no reward and no retry
- **GIVEN** the referrer of an `ATTRIBUTED` referral was erased (no code row)
- **WHEN** `OrderCompleted` for the referee is consumed
- **THEN** no reward is created, the referral stays `ATTRIBUTED`, the buyer's completed-order fact is stored, the handler returns success, and nothing is written to the DLQ
- **VERIFIED BY**: contexts/growth/referral/internal/consumer TestOrderCompletedForErasedReferrerIsNoOp

#### Scenario: A return for an erased referrer's reward is a no-op
- **GIVEN** a `RELEASED` reward whose referrer has no code row
- **WHEN** `OrderReturnsClosed` for its order is consumed
- **THEN** the reward stays `RELEASED`, the handler returns success and nothing is written to the DLQ
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/returns_closed_test.go` `TestAClosingForAnErasedReferrerIsNoOp`

#### Scenario: The sweeper voids a legacy pending reward of an erased referrer
- **GIVEN** a due `PENDING` reward whose referrer has no code row, and a due `PENDING` reward of another referrer with a code row
- **WHEN** a sweep runs
- **THEN** the first reward is `VOID` with no outbox row, the second is `RELEASED`, and the sweep logs no failure
- **VERIFIED BY**: contexts/growth/referral/internal/referral TestSweepVoidsRewardOfErasedReferrer

#### Scenario: A sweep of an erased referrer's reward does not repeat
- **GIVEN** the sweeper voided a reward of an erased referrer
- **WHEN** the next sweep runs
- **THEN** that reward is not selected again and no error is logged
- **VERIFIED BY**: contexts/growth/referral/internal/store TestVoidedRewardOfErasedReferrerIsNotReselected

#### Scenario: A referrer with a code row is processed as before
- **GIVEN** a referrer with a code row and a due `PENDING` reward
- **WHEN** a sweep runs
- **THEN** the reward is released exactly as in the existing sweeper requirement
- **VERIFIED BY**: contexts/growth/referral/internal/referral TestSweepReleasesDueReward

## REMOVED Requirements

### Requirement: A return before release voids the reward

**Reason**: A request alone no longer ends a reward; only an order whose goods all went back does.

**Migration**: "An order returned in full voids the reward" of this capability.
