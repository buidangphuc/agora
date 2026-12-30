## MODIFIED Requirements

### Requirement: A return before release voids the reward

`referral` SHALL consume `order.events` `platform.order.v1.ReturnRequested`. When a reward linked to the event's order id is `PENDING` or `HELD`, it SHALL set it to `VOID` and set its referral back to `ATTRIBUTED` in one transaction, so a later `OrderCompleted` of the same invitee can qualify again. A `ReturnRequested` for an order with no reward, or whose reward is already `RELEASED` or `VOID`, SHALL change nothing. A void and a release of the same reward SHALL never both succeed: a release SHALL be conditional on the current status `PENDING` and a void on `PENDING` or `HELD`.

#### Scenario: A return voids a pending reward
- **WHEN** `ReturnRequested` for order `o1` is consumed while its reward is `PENDING`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED`, and `alice`'s `pending_xu` is 0
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestReturnRequestedVoidsPendingReward`

#### Scenario: The next order qualifies again after a void
- **WHEN** the reward of `o1` was voided and `OrderCompleted` for a new order `o3` of `bob` is consumed
- **THEN** a new `PENDING` reward exists for `o3` and the referral is `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestRequalifyAfterVoid`

#### Scenario: A return after release changes nothing
- **WHEN** `ReturnRequested` for order `o1` is consumed after its reward was `RELEASED`
- **THEN** the reward stays `RELEASED` and `alice`'s `released_xu` is unchanged
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestReturnAfterReleaseIgnored`

#### Scenario: A return for an unrelated order is ignored
- **WHEN** `ReturnRequested` is consumed for an order that has no reward
- **THEN** no row changes and no event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestReturnRequestedUnknownOrder`

#### Scenario: A release and a void racing on one reward end in exactly one state
- **WHEN** the sweeper release and a `ReturnRequested` for the same pending reward run concurrently
- **THEN** the reward ends `RELEASED` with a `ReferralRewardReleased` outbox row, or `VOID` with none, never both
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestReleaseAndVoidAreMutuallyExclusive`

#### Scenario: Referral review: A return ends a held reward
- **WHEN** `ReturnRequested` for order `o1` is consumed while its reward is `HELD`
- **THEN** the reward is `VOID`, the referral is `ATTRIBUTED` and the next completed order of the invitee creates a new reward
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReturnEndsAHeldReward`

### Requirement: A sweeper releases due rewards under daily and lifetime caps

Every `REFERRAL_RELEASE_SWEEP_INTERVAL` `referral` SHALL select `PENDING` rewards with `release_at <= now`, oldest `release_at` first, and for each one in a transaction that locks the inviter's code row it SHALL first hold a reward with a review signal (see "A suspicious reward is held") and otherwise release the reward when the inviter has fewer than `REFERRAL_DAILY_CAP` rewards whose `released_at` falls on the current calendar day in `REFERRAL_CAP_TIMEZONE`, and, as defence in depth (it matters only when `REFERRAL_LIFETIME_CAP` is lowered by configuration after rewards were created, since qualify time already enforces the cap), fewer than `REFERRAL_LIFETIME_CAP` `RELEASED` rewards. Releasing SHALL set the reward to `RELEASED` with `released_at = now`, the referral to `REWARDED`, and write an outbox row `ReferralRewardReleased{reward_id, referrer_id, referee_id, amount_xu, released_at}`. A due reward whose inviter is at the daily cap SHALL stay `PENDING` and be retried on the next sweep until the day changes. The reward amount SHALL be released in xu as stored and never converted. Several sweeper instances SHALL be safe: a reward is released at most once.

#### Scenario: A due reward is released and announced
- **WHEN** a `PENDING` reward of 10000 has `release_at` 10 seconds ago and a sweep runs
- **THEN** the reward is `RELEASED` with `released_at` set, the referral is `REWARDED`, `released_xu` of the inviter is 10000, and `referral.events` carries one `ReferralRewardReleased` with `amount_xu` 10000
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepReleasesDueReward`

#### Scenario: A reward whose window has not ended stays pending
- **WHEN** a sweep runs while a `PENDING` reward has `release_at` one hour in the future
- **THEN** the reward stays `PENDING` and no outbox row is written
- **VERIFIED BY**: `contexts/growth/referral/internal/referral` `TestSweepKeepsFutureReward`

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
- **WHEN** the stack runs with `REFERRAL_RELEASE_SWEEP_INTERVAL=1s` and `RETURN_WINDOW=3s`, and an invitee's first order completes
- **THEN** the inviter's reward is `RELEASED` within `RETURN_WINDOW` plus 2 seconds and `released_xu` shows 10000 through `GetMyReferral`
- **VERIFIED BY**: `contexts/growth/referral/internal/referral/sweeper_test.go` `TestSweepReleasesDueReward`, `TestSweepKeepsFutureReward`; `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestConcurrentSweepReleasesOnce`; `contexts/growth/referral/internal/app/reward_release_test.go` `TestAppReleasesADueRewardWithinTwiceTheInterval`

## ADDED Requirements

### Requirement: A suspicious reward is held

When the sweep reaches a due `PENDING` reward without a resolution, `referral` SHALL compute four signals under the lock on the inviter's code row, and SHALL set the reward to `HELD` with the found signals instead of releasing it when at least one is true:
`self_shop`: the order was bought in the inviter's own shop;
`same_shop`: at least `REFERRAL_HOLD_SAME_SHOP_ORDERS` (default 3) invited first orders of the inviter, and more than half of them, were bought in the shop of this order, where an order counts unless its reward is `VOID` without a decision of an admin;
`signup_burst`: the invited account registered in a span of 24 hours in which at least `REFERRAL_HOLD_SIGNUP_BURST` (default 5) accounts invited by the same inviter registered;
`small_order`: the money paid for the order is less than the reward.
A held reward SHALL publish no event, SHALL leave the referral `QUALIFIED`, SHALL count for the lifetime cap and SHALL be part of `pending_xu`. `ListReferralRewards` SHALL return it with the status `HELD` and without the signals. Both limits SHALL be checked at start. For the signals `ApplyOrderCompleted` SHALL store the seller and the total of the order with the reward.

#### Scenario: Referral review: Each signal holds at its limit and not below it
- **WHEN** the signals are computed at the limit of each signal and one step below it
- **THEN** exactly that signal is found at the limit and none below it
- **VERIFIED BY**: `contexts/growth/referral/internal/store/hold_signals_test.go` `TestEachSignalIsFoundAtItsLimitAndNotBelow`

#### Scenario: Referral review: A first order in the inviter's own shop is held
- **WHEN** a seller invites a buyer, the first order of that buyer is in the shop of the seller, and the sweep runs after the return window
- **THEN** the reward is `HELD` with the signal `self_shop`, no `ReferralRewardReleased` is written and the referral stays `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAFirstOrderInTheInvitersShopIsHeld`

#### Scenario: Referral review: The signals see the orders and accounts of the inviter
- **WHEN** three invited first orders are in one shop, or five invited accounts registered within 24 hours, and the sweep runs
- **THEN** the due rewards are `HELD` with `same_shop` or `signup_burst`, and the rewards of another inviter are released
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestTheSignalsSeeTheOrdersAndAccountsOfTheInviter`

#### Scenario: Referral review: Two sweeps give one state
- **WHEN** two sweeps run at the same time over a suspicious reward and an ordinary one
- **THEN** the first is `HELD` once without an event and the second is released once
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestTwoSweepsGiveOneState`

#### Scenario: Referral review: A held reward counts for the lifetime cap
- **WHEN** an inviter with a lifetime cap of 1 has one `HELD` reward and a second invitee completes an order
- **THEN** no reward is created, the referral of the second invitee is `CAPPED`, and `pending_xu` still holds the held reward
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAHeldRewardCountsForTheLifetimeCap`

#### Scenario: Referral review: An invalid limit stops the start
- **WHEN** `REFERRAL_HOLD_SAME_SHOP_ORDERS` is 1 or `REFERRAL_HOLD_SIGNUP_BURST` is 0
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/hold_settings_test.go` `TestInvalidHoldLimitsAreRefused`

### Requirement: An admin resolves held rewards

`ReferralService` SHALL offer `ListHeldRewards(status, page)`, which lists the rewards that were held, newest first, with the inviter, the invited account, the order, the shop, the total of the order, the signals and the decision, and `ResolveHeldReward(reward_id, resolution, note)`. Both SHALL need the scope `admin`: a caller without a principal SHALL get `UNAUTHENTICATED` and any other caller `PERMISSION_DENIED`. An unspecified status SHALL mean `HELD`. A resolve SHALL need the resolution `RELEASE` or `VOID` and a note of 1 to 500 characters, else `INVALID_ARGUMENT`. It SHALL write the audit event `referral.reward_resolve` first and SHALL change nothing and answer `UNAVAILABLE` when that fails. It SHALL change the reward only from `HELD`, else `FAILED_PRECONDITION`, and SHALL store the decision, the admin, the time and the note. `RELEASE` SHALL set the reward back to `PENDING`; the sweep SHALL then release it under both caps without computing the signals. `VOID` SHALL end the reward and SHALL leave the referral `QUALIFIED`, so that a later order earns nothing. The service SHALL refuse to start without `UPSTREAM_AUDIT_ADDR`.

#### Scenario: Referral review: Only an admin lists and resolves
- **WHEN** a caller without a principal, a buyer and an admin call both RPCs
- **THEN** the first gets `UNAUTHENTICATED`, the second `PERMISSION_DENIED`, nothing changes for either, and the admin succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestOnlyAnAdminListsAndResolvesHeldRewards`

#### Scenario: Referral review: The queue shows the signals and the decision
- **WHEN** an admin lists held rewards page by page, and lists the voided ones after a decision
- **THEN** each page holds the next rewards with their signals, order and shop, and the voided reward carries the decision, the admin and the note
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestTheQueueShowsTheSignalsAndTheDecision`

#### Scenario: Referral review: A decision is audited first
- **WHEN** an admin resolves a held reward while audit answers, and another one while audit is down
- **THEN** the first writes one event `referral.reward_resolve` before the change, and the second answers `UNAVAILABLE` and leaves the reward `HELD`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestADecisionIsAuditedFirst`

#### Scenario: Referral review: An invalid decision is refused
- **WHEN** an admin resolves without a resolution, without a note, with a note of 501 characters, an unknown reward, or a reward that is not held
- **THEN** the answers are `INVALID_ARGUMENT` for the first three, `NOT_FOUND` and `FAILED_PRECONDITION`, and no audit event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestAnInvalidDecisionIsRefused`

#### Scenario: Referral review: A released decision keeps the caps
- **WHEN** an admin releases a held reward whose inviter is at the daily cap, and the sweep runs on that day and on the next
- **THEN** the reward stays `PENDING` on that day, is `RELEASED` on the next with one event, and the signals do not hold it again
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReleasedDecisionKeepsTheCapsAndSkipsTheSignals`

#### Scenario: Referral review: A voided reward is not earned again
- **WHEN** an admin voids a held reward and the invitee completes another order
- **THEN** no new reward exists and the referral is still `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardIsNotEarnedAgain`

#### Scenario: Referral review: Two admins decide at the same time
- **WHEN** two admins resolve one held reward at the same time with different decisions
- **THEN** one succeeds, the other is refused as not held, and the stored decision is the one of the first
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestTwoDecisionsGiveOneState`

#### Scenario: Referral review: An admin stops a self-made reward end to end
- **WHEN** a seller invites a buyer who buys first in the shop of the seller, the return window ends, and an admin voids the held reward through the gateway
- **THEN** the seller sees the reward as held and then no reward, no `ReferralRewardReleased` is published for it, and the audit log has one `referral.reward_resolve` of the admin
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/event_contract_test.go` `TestTheCompletedOrderThatOrderProducesIsHeldInTheInvitersOwnShop`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAFirstOrderInTheInvitersShopIsHeld`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardLeavesTheInviterNothing`; `contexts/growth/referral/internal/app/reward_review_test.go` `TestAppAuditsTheVoidOfAHeldReward`

#### Scenario: Referral review: The service needs the audit address
- **WHEN** `referral` starts without `UPSTREAM_AUDIT_ADDR`
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/hold_settings_test.go` `TestTheAuditAddressIsRequired`
