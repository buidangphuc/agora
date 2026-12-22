## ADDED Requirements

### Requirement: A plan charge is recorded before it is sent

Before `ChargeSellerFee` is called, by `Subscribe` or by the renewal sweep, the system SHALL commit a charge attempt on the seller's subscription row: plan id, period (`period_seq+1`) and amount. The charge SHALL use the recorded plan, period and amount. The attempt SHALL be removed when the term starts or when the charge returns FAILED_PRECONDITION, and SHALL be kept after any other error. A repeated charge of the same plan, period and amount SHALL replay the same key.

When an open attempt for the next period differs from the wanted charge (another plan, another price, or no charge at all because `Subscribe` names the current plan, a lower one or FREE, or because the sweep finds renewal off or a FREE target), `Subscribe` and the sweep SHALL first ask team-payment whether the attempt's key is booked, without booking anything:
- booked: the paid plan's term SHALL start without a new charge. `Subscribe` SHALL return that subscription, and SHALL record the requested plan as pending when its tier is lower than the paid one. The sweep SHALL keep `auto_renew` and a pending plan other than the paid one.
- not booked: the attempt SHALL be replaced or removed, and the wanted action SHALL proceed.
- unknown: `Subscribe` SHALL return UNAVAILABLE, send no charge and change nothing; the sweep SHALL treat it as a transient error.

`Cancel` SHALL leave the attempt for the sweep.

#### Scenario: Choosing a higher plan after a lost response resumes the paid plan
- **WHEN** the fee of `Subscribe(plan_pro)` was booked but the reply or the commit was lost, and the seller calls `Subscribe(plan_premium)`
- **THEN** the response is an ACTIVE PRO subscription, the wallet holds one SUBSCRIPTION_FEE of 199000, and only a further `Subscribe(plan_premium)` charges 499000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeOtherPlanAfterLostReplyResumesPaidPlan`, `TestSubscribeOtherPlanAfterLostCommitResumesPaidPlan`

#### Scenario: Choosing a lower plan after a lost response keeps the paid plan and defers the lower one
- **WHEN** the fee of `Subscribe(plan_premium)` was booked but the reply was lost, and the seller calls `Subscribe(plan_pro)`
- **THEN** the subscription is ACTIVE PREMIUM with pending plan PRO and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeLowerPlanAfterLostReplyDefersIt`

#### Scenario: Keeping or lowering the plan after a lost upgrade response starts the paid plan
- **WHEN** the PREMIUM upgrade fee of a PRO seller was booked but the reply was lost, and the seller calls `Subscribe(plan_pro)` or `Subscribe(plan_free)`
- **THEN** the subscription is ACTIVE PREMIUM with the requested plan pending, and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeWithoutChargeAfterLostUpgradeReplyResumesPaidPlan`, `TestSubscribeFreeAfterLostFirstReplyResumesPaidPlan`

#### Scenario: Keeping the plan after an upgrade that was never booked removes the attempt
- **WHEN** the PREMIUM upgrade of a PRO seller failed before team-payment booked a fee, and the seller calls `Subscribe(plan_pro)`
- **THEN** while team-payment is unavailable the call returns UNAVAILABLE, and afterwards PRO stays ACTIVE with no fee and no open attempt
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeWithoutChargeRemovesUnbookedAttempt`

#### Scenario: Choosing another plan after a charge that was never booked charges only the new plan
- **WHEN** `Subscribe(plan_pro)` failed before team-payment booked a fee and the seller calls `Subscribe(plan_premium)`
- **THEN** the subscription is ACTIVE PREMIUM and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeOtherPlanAfterUnbookedAttemptReplacesIt`

#### Scenario: Another plan is refused while the first charge cannot be checked
- **WHEN** the reply for PRO was lost and team-payment is unavailable while the seller calls `Subscribe(plan_premium)`
- **THEN** the call returns UNAVAILABLE and no charge for PREMIUM is sent
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeOtherPlanRefusedWhileOutcomeUnknown`

#### Scenario: A price change after a lost response does not lose the paid plan
- **WHEN** the fee of `Subscribe(plan_pro)` was booked at 199000, the reply was lost, the catalog price changes and the seller retries
- **THEN** PRO is ACTIVE and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeRetryAfterPriceChangeKeepsPaidPlan`

#### Scenario: A downgrade chosen after a lost renewal response does not charge twice
- **WHEN** the PREMIUM renewal fee was booked but the reply was lost, the seller subscribes to PRO, and the sweep runs again
- **THEN** `Subscribe` renews PREMIUM for one term with pending plan PRO, the sweep changes nothing and the wallet holds one fee of 499000 for the period
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepPlanChangeAfterLostReplyKeepsPaidPlan`

#### Scenario: A cancel after a lost renewal response keeps the paid term
- **WHEN** the PRO renewal fee was booked but the reply was lost, the seller cancels, and the sweep runs again
- **THEN** the paid term is ACTIVE with `auto_renew` false, and at its end the status is `cancelled` with no further fee
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepCancelAfterLostReplyKeepsPaidTerm`

#### Scenario: Renewal after an upgrade whose response was lost applies the upgrade
- **WHEN** a PRO seller's PREMIUM upgrade fee was booked but the reply was lost, and the PRO period ends
- **THEN** the sweep starts a PREMIUM term and no PRO fee is charged
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepAppliesUpgradePaidWithLostReply`

#### Scenario: Renewal replaces an attempt that was never booked
- **WHEN** a PRO seller's PREMIUM upgrade was never booked and the PRO period ends
- **THEN** the sweep renews PRO with one fee of 199000
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepReplacesUnbookedAttempt`

#### Scenario: A price change after a lost renewal response does not lapse the seller
- **WHEN** the PRO renewal fee was booked at 199000, the reply was lost, the price changes and the sweep runs after the retry window
- **THEN** the paid term is ACTIVE and the wallet holds one fee of 199000
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepPriceChangeAfterLostReplyDoesNotLapse`

#### Scenario: A renewal that lapsed after a lost response is resumed by the next subscribe
- **WHEN** the PRO renewal fee was booked, every later attempt failed until the seller lapsed, and the seller calls `Subscribe(plan_premium)`
- **THEN** the paid PRO term is ACTIVE and no second fee is charged
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSubscribeOtherPlanAfterLapsedPaidRenewalResumesIt`

## MODIFIED Requirements

### Requirement: Subscribing to a higher plan charges the wallet and starts a term

When a seller subscribes to a plan whose tier is higher than the seller's current plan (FREE when none), the system SHALL call `PaymentService.ChargeSellerFee` with the seller's id, the full new-plan price read from the catalog, `kind` SUBSCRIPTION and `reference_id` `sub:<subscription_id>:<period_seq+1>:<plan_id>`, and only after success SHALL activate the plan with `current_period_start` = now, `current_period_end` = now + `term_days`, `auto_renew` true and no pending plan. The charge SHALL be preceded by a committed charge attempt as defined in "A plan charge is recorded before it is sent". The seller id SHALL come only from the authenticated principal.

#### Scenario: FREE seller subscribes to PRO
- **WHEN** a FREE seller whose withdrawable balance is 500000 calls `Subscribe(plan_pro)`
- **THEN** exactly one `ChargeSellerFee` for amount 199000 is made, the response subscription is ACTIVE with `current_period_end` 30 days after now and `auto_renew` true, and `GetEntitlements` returns tier PRO
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeUpgradeChargesAndActivates`

#### Scenario: Insufficient withdrawable balance is rejected
- **WHEN** a FREE seller whose withdrawable balance is 100000 calls `Subscribe(plan_pro)` and team-payment answers FAILED_PRECONDITION
- **THEN** `Subscribe` returns FAILED_PRECONDITION, the seller stays FREE and no subscription row is ACTIVE
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeInsufficientBalanceChangesNothing`

#### Scenario: Payment service unavailable fails without state change
- **WHEN** `Subscribe(plan_pro)` is called and `ChargeSellerFee` times out after 2 s
- **THEN** `Subscribe` returns UNAVAILABLE and the stored plan, status, period, `auto_renew`, pending plan and `period_seq` are the previous ones; only the charge attempt is recorded
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribePaymentUnavailableChangesNothing`

#### Scenario: Retry after a lost response is not charged twice
- **WHEN** `ChargeSellerFee` succeeded but the commit failed, and the seller calls `Subscribe(plan_pro)` again
- **THEN** the second call sends the same `reference_id`, receives `created=false`, activates PRO and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeRetryReplaysChargeKey`

#### Scenario: A first-time seller's retry is not charged twice
- **WHEN** a seller with no subscription row calls `Subscribe(plan_pro)`, the fee is booked, the commit fails and the seller calls `Subscribe(plan_pro)` again
- **THEN** both calls send the same `reference_id` and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeFirstPlanRetryReplaysChargeKey`; team-promotion `internal/store` `TestSubscriptionLock_PlaceholderIDSurvivesRollback`

#### Scenario: Upgrade charges the full price without proration
- **WHEN** a PRO seller 10 days into a term calls `Subscribe(plan_premium)`
- **THEN** the charge amount is 499000, the new `current_period_start` is now and `current_period_end` is now + 30 days
- **VERIFIED BY**: team-promotion `internal/subscription` `TestSubscribeUpgradeNoProration`

#### Scenario: Missing or unknown plan id is invalid
- **WHEN** `Subscribe` is called with an empty `plan_id` or an id absent from the catalog
- **THEN** it returns INVALID_ARGUMENT for the empty id and NOT_FOUND for the unknown id, and no `ChargeSellerFee` call is made
- **VERIFIED BY**: team-promotion `internal/rpc` `TestSubscribeRejectsBadPlanWithoutCharging`

#### Scenario: Subscribe without seller scope is denied
- **WHEN** a principal without `listing.write` calls `Subscribe`
- **THEN** it returns PERMISSION_DENIED and no `ChargeSellerFee` call is made
- **VERIFIED BY**: team-promotion `internal/rpc` `TestSubscribeRequiresSellerScope`

#### Scenario: Concurrent subscribes charge once
- **WHEN** two `Subscribe(plan_pro)` calls for the same seller run concurrently against a real database
- **THEN** one SUBSCRIPTION_FEE entry exists and both calls return an ACTIVE PRO subscription
- **VERIFIED BY**: team-promotion `internal/store` `TestConcurrentSubscribeSingleCharge_SubscriptionRowTwoCallsChargeOnce`

### Requirement: The renewal sweep renews, defers or lapses due subscriptions

For each ACTIVE subscription with `current_period_end` <= now the sweeper SHALL, under `FOR UPDATE SKIP LOCKED`: set the seller to FREE with status `cancelled` when `auto_renew` is false; otherwise charge the target plan (pending plan if set, else the current plan) once per period with key `sub:<id>:<period_seq+1>:<plan_id>` and start a new term at the renewal instant; lapse to FREE with status `expired` when the target is FREE or the charge returns FAILED_PRECONDITION. Before any of these the sweeper SHALL resolve an open charge attempt as defined in "A plan charge is recorded before it is sent". A transient charge or lookup error SHALL leave the plan, status, period and `period_seq` unchanged until `SUBSCRIPTION_RENEWAL_RETRY_WINDOW` after the period end, then lapse to FREE and keep the charge attempt.

#### Scenario: Auto-renew charges one fee per period
- **WHEN** a PRO seller with `auto_renew` true and a funded wallet reaches `current_period_end` and the sweep runs twice
- **THEN** one SUBSCRIPTION_FEE of 199000 exists for the period and `current_period_end` moved forward by 30 days
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepRenewsOncePerPeriod`

#### Scenario: Cancelled subscription lapses to FREE
- **WHEN** the period of a PRO seller with `auto_renew` false ends and the sweep runs
- **THEN** no charge is made, `GetEntitlements` returns FREE and the stored status is `cancelled`
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepCancelledLapsesToFree`

#### Scenario: Pending downgrade renews at the lower price
- **WHEN** the period of a PREMIUM seller with pending plan PRO ends and the sweep runs
- **THEN** the charge amount is 199000, the plan is PRO and `pending_plan_id` is empty
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepAppliesPendingDowngrade`

#### Scenario: Failed renewal charge sets the seller to FREE
- **WHEN** the renewal charge returns FAILED_PRECONDITION
- **THEN** `GetEntitlements` returns FREE, the stored status is `expired` and the seller's existing listings are untouched
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepInsufficientBalanceLapsesToFree`

#### Scenario: Transient payment error is retried inside the window
- **WHEN** the charge returns UNAVAILABLE 10 minutes after the period end with a 1 h retry window
- **THEN** the row stays ACTIVE with the same plan and period, and the next sweep charges again with the same key
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepTransientErrorRetriesWithinWindow`

#### Scenario: Retry window exhausted lapses the seller
- **WHEN** the charge still returns UNAVAILABLE 61 minutes after the period end
- **THEN** the seller lapses to FREE with status `expired`
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepTransientErrorPastWindowLapses`

#### Scenario: Two sweepers do not double charge
- **WHEN** two sweepers run concurrently against one due row on a real database
- **THEN** one SUBSCRIPTION_FEE entry exists for the period
- **VERIFIED BY**: team-promotion `internal/consumer` `TestSweepConcurrentSweepersSingleCharge`
