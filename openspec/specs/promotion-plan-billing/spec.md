# promotion-plan-billing Specification

## Purpose
Defines paid seller plans in promotion: integer VND prices per 30-day term, charging the seller wallet on subscribe and renewal, downgrade, cancel and resume at the period boundary, and the renewal sweep that renews, defers or lapses due subscriptions.

## Requirements

### Requirement: Plan catalog prices are integer VND per 30-day term

`ListPlans` SHALL return FREE price 0, PRO price 199000 and PREMIUM price 499000, each with `term_days` 30, as integer VND per term. The initial migration SHALL seed these plans.

#### Scenario: Catalog shows the seeded prices
- **WHEN** a client calls `ListPlans` on a freshly migrated database
- **THEN** the plans are returned as (0, 30), (199000, 30) and (499000, 30) for price and term_days in tier order
- **VERIFIED BY**: `promotion` `internal/store` `TestSeededPlanPrices_CatalogRows`, `TestSeededPlanPrices_ListPlans`

#### Scenario: Go catalog and migrated rows agree
- **WHEN** `DefaultPlans()` is compared with the rows of `subscription_plans` after all migrations
- **THEN** id, tier, price, term_days and limits are equal for all three plans
- **VERIFIED BY**: `promotion` `internal/store` `TestDefaultPlansMatchMigratedCatalog_GoCatalogAndMigratedRowsAgree`

#### Scenario: Non-positive term is rejected by the schema
- **WHEN** a plan row is inserted or updated with `term_days` 0
- **THEN** the database rejects the write with a check-constraint violation and the catalog is unchanged
- **VERIFIED BY**: `promotion` `internal/store` `TestPlanTermDaysMustBePositive_SchemaRejectsZero`

### Requirement: Subscribing to a higher plan charges the wallet and starts a term

When a seller subscribes to a plan whose tier is higher than the seller's current plan (FREE when none), the system SHALL call `PaymentService.ChargeSellerFee` with the seller's id, the full new-plan price read from the catalog, `kind` SUBSCRIPTION and `reference_id` `sub:<subscription_id>:<period_seq+1>:<plan_id>`, and only after success SHALL activate the plan with `current_period_start` = now, `current_period_end` = now + `term_days`, `auto_renew` true and no pending plan. The charge SHALL be preceded by a committed charge attempt as defined in "A plan charge is recorded before it is sent". The seller id SHALL come only from the authenticated principal.

#### Scenario: FREE seller subscribes to PRO
- **WHEN** a FREE seller whose wallet balance is 500000 calls `Subscribe(plan_pro)`
- **THEN** exactly one `ChargeSellerFee` for amount 199000 is made, the response subscription is ACTIVE with `current_period_end` 30 days after now and `auto_renew` true, and `GetEntitlements` returns tier PRO
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeUpgradeChargesAndActivates`

#### Scenario: Insufficient withdrawable balance is rejected
- **WHEN** a FREE seller whose wallet balance is 100000 calls `Subscribe(plan_pro)` and `payment` answers FAILED_PRECONDITION
- **THEN** `Subscribe` returns FAILED_PRECONDITION, the seller stays FREE and no subscription row is ACTIVE
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeInsufficientBalanceChangesNothing`

#### Scenario: Payment service unavailable fails without state change
- **WHEN** `Subscribe(plan_pro)` is called and `ChargeSellerFee` times out after 2 s
- **THEN** `Subscribe` returns UNAVAILABLE and the stored plan, status, period, `auto_renew`, pending plan and `period_seq` are the previous ones; only the charge attempt is recorded
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribePaymentUnavailableChangesNothing`

#### Scenario: Retry after a lost response is not charged twice
- **WHEN** `ChargeSellerFee` succeeded but the commit failed, and the seller calls `Subscribe(plan_pro)` again
- **THEN** the second call sends the same `reference_id`, receives `created=false`, activates PRO and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeRetryReplaysChargeKey`

#### Scenario: A first-time seller's retry is not charged twice
- **WHEN** a seller with no subscription row calls `Subscribe(plan_pro)`, the fee is booked, the commit fails and the seller calls `Subscribe(plan_pro)` again
- **THEN** both calls send the same `reference_id` and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeFirstPlanRetryReplaysChargeKey`; `promotion` `internal/store` `TestSubscriptionLock_PlaceholderIDSurvivesRollback`

#### Scenario: Upgrade charges the full price without proration
- **WHEN** a PRO seller 10 days into a term calls `Subscribe(plan_premium)`
- **THEN** the charge amount is 499000, the new `current_period_start` is now and `current_period_end` is now + 30 days
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeUpgradeNoProration`

#### Scenario: Missing or unknown plan id is invalid
- **WHEN** `Subscribe` is called with an empty `plan_id` or an id absent from the catalog
- **THEN** it returns INVALID_ARGUMENT for the empty id and NOT_FOUND for the unknown id, and no `ChargeSellerFee` call is made
- **VERIFIED BY**: `promotion` `internal/rpc` `TestSubscribeRejectsBadPlanWithoutCharging`

#### Scenario: Subscribe without seller scope is denied
- **WHEN** a principal without `listing.write` calls `Subscribe`
- **THEN** it returns PERMISSION_DENIED and no `ChargeSellerFee` call is made
- **VERIFIED BY**: `promotion` `internal/rpc` `TestSubscribeRequiresSellerScope`

#### Scenario: Concurrent subscribes charge once
- **WHEN** two `Subscribe(plan_pro)` calls for the same seller run concurrently against a real database
- **THEN** one SUBSCRIPTION_FEE entry exists and both calls return an ACTIVE PRO subscription
- **VERIFIED BY**: `promotion` `internal/store` `TestConcurrentSubscribeSingleCharge_SubscriptionRowTwoCallsChargeOnce`

### Requirement: Downgrade, cancel and resume take effect at the period boundary

When a seller subscribes to a lower-tier plan the system SHALL charge nothing, keep the current plan until `current_period_end` and record the lower plan as pending. `CancelSubscription` SHALL set `auto_renew` false, clear any pending plan and keep the plan until `current_period_end`. Subscribing to the current plan SHALL charge nothing and SHALL revert a pending downgrade and `auto_renew` false.

#### Scenario: Downgrade is deferred
- **WHEN** a PREMIUM seller with 12 days left calls `Subscribe(plan_pro)`
- **THEN** no `ChargeSellerFee` call is made, `GetEntitlements` still returns PREMIUM and `GetMySubscription` shows the same `current_period_end`
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeDowngradeDeferred`

#### Scenario: Cancel keeps the plan until the end
- **WHEN** a PRO seller calls `CancelSubscription`
- **THEN** the response has `auto_renew` false, the same `current_period_end` and the tier PRO, and a second `CancelSubscription` returns the same state
- **VERIFIED BY**: `promotion` `internal/subscription` `TestCancelStopsAutoRenewKeepsPlan`

#### Scenario: Cancel without a paid plan is rejected
- **WHEN** a FREE seller calls `CancelSubscription`
- **THEN** it returns FAILED_PRECONDITION and no row is written
- **VERIFIED BY**: `promotion` `internal/subscription` `TestCancelFreeSellerRejected`

#### Scenario: Re-subscribing to the current plan resumes renewal
- **WHEN** a PRO seller with `auto_renew` false calls `Subscribe(plan_pro)`
- **THEN** no `ChargeSellerFee` call is made and the subscription has `auto_renew` true
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeCurrentPlanResumes`

#### Scenario: Cancel without seller scope is denied
- **WHEN** a principal without `listing.write` calls `CancelSubscription`
- **THEN** it returns PERMISSION_DENIED and the subscription is unchanged
- **VERIFIED BY**: `promotion` `internal/rpc` `TestCancelSubscriptionRequiresSellerScope`

### Requirement: GetMySubscription and CancelSubscription act on the caller's own subscription

`GetMySubscription` and `CancelSubscription` SHALL read and change only the subscription of the authenticated seller. `GetMySubscription` SHALL return an empty response for a seller on FREE. `gateway` SHALL forward both RPCs and SHALL NOT expose `ChargeSellerFee`.

#### Scenario: Paid seller reads own subscription
- **WHEN** a PRO seller calls `GetMySubscription`
- **THEN** the response carries plan PRO, status ACTIVE, `current_period_end` and `auto_renew`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestGetMySubscriptionReturnsOwn`

#### Scenario: FREE seller gets an empty response
- **WHEN** a seller with no ACTIVE row calls `GetMySubscription`
- **THEN** the response has no subscription and the status code is OK
- **VERIFIED BY**: `promotion` `internal/rpc` `TestGetMySubscriptionFreeIsEmpty`

#### Scenario: Another seller's subscription is not reachable
- **WHEN** seller B calls `GetMySubscription` or `CancelSubscription` while seller A holds PRO
- **THEN** B sees no subscription for A, A's `auto_renew` stays true and no request field can name A
- **VERIFIED BY**: `promotion` `internal/rpc` `TestSubscriptionRPCsIgnoreOtherSellers`

#### Scenario: Unauthenticated call is denied at the edge
- **WHEN** a client without a token calls `GetMySubscription` or `CancelSubscription` through `gateway`
- **THEN** the gateway returns UNAUTHENTICATED and `promotion` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestSubscriptionRoutesRequireAuth`

#### Scenario: Gateway forwards the new RPCs and never ChargeSellerFee
- **WHEN** an authenticated seller calls both new RPCs through the gateway and a client requests `ChargeSellerFee`
- **THEN** the two calls reach `promotion` and the `ChargeSellerFee` path is not registered (404)
- **VERIFIED BY**: `gateway` `internal/edge` `TestSubscriptionForwardsNewRPCsOnly`

### Requirement: The renewal sweep renews, defers or lapses due subscriptions

For each ACTIVE subscription with `current_period_end` <= now the sweeper SHALL, under `FOR UPDATE SKIP LOCKED`: set the seller to FREE with status `cancelled` when `auto_renew` is false; otherwise charge the target plan (pending plan if set, else the current plan) once per period with key `sub:<id>:<period_seq+1>:<plan_id>` and start a new term at the renewal instant; lapse to FREE with status `expired` when the target is FREE or the charge returns FAILED_PRECONDITION. Before any of these the sweeper SHALL resolve an open charge attempt as defined in "A plan charge is recorded before it is sent". The sweeper SHALL read the account status of the seller under the seller lock, once when it prepares a charge and once more before it sends it. WHEN the account is banned and no earlier charge of the period was booked, THE SYSTEM SHALL charge nothing and SHALL lapse the seller to FREE with status `cancelled`. WHEN the account is suspended and the suspension has not reached its end, THE SYSTEM SHALL charge nothing and SHALL leave the subscription unchanged; the retry window SHALL NOT end it. A transient charge or lookup error SHALL leave the plan, status, period and `period_seq` unchanged until `SUBSCRIPTION_RENEWAL_RETRY_WINDOW` after the period end, then lapse to FREE and keep the charge attempt.

#### Scenario: Auto-renew charges one fee per period
- **WHEN** a PRO seller with `auto_renew` true and a funded wallet reaches `current_period_end` and the sweep runs twice
- **THEN** one SUBSCRIPTION_FEE of 199000 exists for the period and `current_period_end` moved forward by 30 days
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepRenewsOncePerPeriod`

#### Scenario: Cancelled subscription lapses to FREE
- **WHEN** the period of a PRO seller with `auto_renew` false ends and the sweep runs
- **THEN** no charge is made, `GetEntitlements` returns FREE and the stored status is `cancelled`
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepCancelledLapsesToFree`

#### Scenario: Pending downgrade renews at the lower price
- **WHEN** the period of a PREMIUM seller with pending plan PRO ends and the sweep runs
- **THEN** the charge amount is 199000, the plan is PRO and `pending_plan_id` is empty
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepAppliesPendingDowngrade`

#### Scenario: Failed renewal charge sets the seller to FREE
- **WHEN** the renewal charge returns FAILED_PRECONDITION
- **THEN** `GetEntitlements` returns FREE, the stored status is `expired` and the seller's existing listings are untouched
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepInsufficientBalanceLapsesToFree`

#### Scenario: Transient payment error is retried inside the window
- **WHEN** the charge returns UNAVAILABLE 10 minutes after the period end with a 1 h retry window
- **THEN** the row stays ACTIVE with the same plan and period, and the next sweep charges again with the same key
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepTransientErrorRetriesWithinWindow`

#### Scenario: Retry window exhausted lapses the seller
- **WHEN** the charge still returns UNAVAILABLE 61 minutes after the period end
- **THEN** the seller lapses to FREE with status `expired`
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepTransientErrorPastWindowLapses`

#### Scenario: Two sweepers do not double charge
- **WHEN** two sweepers run concurrently against one due row on a real database
- **THEN** one SUBSCRIPTION_FEE entry exists for the period
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepConcurrentSweepersSingleCharge`

#### Scenario: Account status: A banned seller is not charged
- **WHEN** the period of a PRO seller with `auto_renew` true ends, the account is banned and the sweep runs
- **THEN** no charge is sent, the plan is FREE and the stored status is `cancelled`
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_account_status_test.go` `TestSweepDoesNotChargeABannedSeller`

#### Scenario: Account status: A suspended seller waits
- **WHEN** the period of a PRO seller ends during a suspension, the sweep runs past the retry window, the suspension ends and the sweep runs again
- **THEN** no charge is sent during the suspension and the row is unchanged, and afterwards exactly one fee is charged
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_account_status_test.go` `TestSweepWaitsForASuspendedSeller`

#### Scenario: Account status: A ban between preparing and charging
- **WHEN** the ban is stored after the charge attempt was recorded and before it is sent
- **THEN** no charge is sent, the attempt is cleared and the plan is FREE
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_account_status_test.go` `TestABanBetweenPrepareAndSettleIsNotCharged`

#### Scenario: Account status: A fee that was already booked still starts its term
- **WHEN** the fee of the period was booked at `payment` before the ban and the sweep runs after it
- **THEN** the term starts and no second fee is charged
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_account_status_test.go` `TestABookedFeeStartsItsTermAfterABan`

### Requirement: The payment upstream is required configuration

`promotion` SHALL read `UPSTREAM_PAYMENT_ADDR` and `UPSTREAM_PAYMENT_TIMEOUT` (default 2s, must be > 0) and `SUBSCRIPTION_RENEWAL_RETRY_WINDOW` (default 1h, must be > 0) and SHALL refuse to start when the address is blank or a duration is not positive. No `*_ENABLED` flag SHALL exist.

#### Scenario: Blank payment address is rejected at startup
- **WHEN** the service starts with `UPSTREAM_PAYMENT_ADDR` empty
- **THEN** config validation fails with an error naming `UPSTREAM_PAYMENT_ADDR` and the process does not serve
- **VERIFIED BY**: `promotion` `internal/config` `TestUpstreamRequiresPaymentAddr`

#### Scenario: Non-positive timeout is invalid
- **WHEN** `UPSTREAM_PAYMENT_TIMEOUT` is 0s
- **THEN** config validation fails with an error naming `UPSTREAM_PAYMENT_TIMEOUT`
- **VERIFIED BY**: `promotion` `internal/config` `TestUpstreamRejectsNonPositivePaymentTimeout`

### Requirement: Paid plan lifecycle works end to end on the real stack

The stack SHALL charge a real wallet through `payment` for a plan subscribed through `gateway`, and SHALL reflect upgrade, cancel and lapse in `GetMySubscription` and in the seller wallet ledger.

#### Scenario: Seller upgrades to PRO and the wallet is debited
- **WHEN** a seller with a wallet balance of at least 199000 calls `Subscribe(plan_pro)` through the gateway
- **THEN** `GetMySubscription` shows PRO ACTIVE with a period end 30 days ahead and the wallet shows one SUBSCRIPTION_FEE of -199000
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/seller_plans.feature` `Paying subscription end to end`; `contexts/growth/promotion/internal/subscription/billing_test.go` `TestSubscribeUpgradeChargesAndActivates`

#### Scenario: Seller without funds cannot upgrade
- **WHEN** a seller with a zero wallet calls `Subscribe(plan_pro)` through the gateway
- **THEN** the call fails with FAILED_PRECONDITION and `GetMySubscription` is still empty
- **VERIFIED BY**: `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`; `contexts/growth/promotion/internal/rpc/subscription_billing_test.go` `TestSubscribeMapsPaymentFailures`; `contexts/payment/payment/internal/rpc/seller_fee_test.go` `TestChargeSellerFee`

#### Scenario: Cancelled plan lapses at period end
- **WHEN** a PRO seller cancels and the period end is brought forward by the test hook of the stack and the sweep runs
- **THEN** `GetEntitlements` returns FREE and no second SUBSCRIPTION_FEE exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/run_test.go` `TestRunLapsesACancelledPlanAtPeriodEnd`, `contexts/growth/promotion/internal/consumer/renewal_test.go` `TestSweepCancelledLapsesToFree`

#### Scenario: Another seller cannot cancel my plan
- **WHEN** seller B calls `CancelSubscription` through the gateway while seller A holds PRO
- **THEN** A's `GetMySubscription` still shows `auto_renew` true
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/subscription_billing_test.go` `TestSubscriptionRPCsIgnoreOtherSellers`

### Requirement: Erasing a seller ends their subscription without a charge

On `identity.events/UserErased` `promotion` SHALL, in the same transaction as the voucher erasure and keyed only by the event's `user_id`, set the seller's `seller_subscriptions` row to plan FREE with status `cancelled`, `auto_renew` false and no pending plan, keeping `id`, `period_seq` and the period dates. It SHALL NOT call `ChargeSellerFee` or refund anything, the renewal sweep SHALL never select that row again, and a seller with no row or with a row that is not ACTIVE, not auto-renewing and has no pending plan SHALL be left unchanged. Redelivery SHALL change nothing, and a store error SHALL roll the whole erasure back for retry.

#### Scenario: Erasure ends an auto-renewing paid plan now
- **GIVEN** seller U holds PRO ACTIVE with `auto_renew` true and a pending downgrade to FREE, and seller W holds PREMIUM ACTIVE with `auto_renew` true
- **WHEN** a `UserErased` event for U is consumed
- **THEN** U's row has plan `plan_free`, status `cancelled`, `auto_renew` false, no pending plan and the same `id` and `period_seq`, `GetActiveSubscriptionBySeller(U)` returns not found, and W's row is unchanged
- **VERIFIED BY**: `promotion` `internal/store` `TestEraseUserEndsPaidSubscription`

#### Scenario: The renewal sweep never charges an erased seller
- **GIVEN** U's PRO subscription was ended by erasure
- **WHEN** the renewal sweep lists due subscriptions at a time after U's old period end
- **THEN** U's row is not listed, so no SUBSCRIPTION_FEE is charged for it
- **VERIFIED BY**: `promotion` `internal/store` `TestEraseUserSubscriptionNotDueForRenewal`

#### Scenario: A seller without a paid plan is unchanged
- **GIVEN** seller V has an expired FREE row with `auto_renew` false and no pending plan, and user X has no subscription row
- **WHEN** a `UserErased` event for V and then one for X are consumed
- **THEN** V's row is byte-identical to before and no row exists for X
- **VERIFIED BY**: `promotion` `internal/store` `TestEraseUserEndsPaidSubscription`

#### Scenario: Redelivery leaves the ended subscription unchanged
- **GIVEN** a `UserErased` event for U was consumed
- **WHEN** the same event and a second event for U are consumed
- **THEN** both complete without error and U's subscription row is unchanged by them
- **VERIFIED BY**: `promotion` `internal/store` `TestEraseUserIdempotent`

#### Scenario: A store error leaves the plan running for retry
- **GIVEN** the promotion database fails after the subscription update but before the commit
- **WHEN** a `UserErased` event for U is consumed
- **THEN** U's subscription is still PRO ACTIVE with `auto_renew` true, U's vouchers are still active, the error is returned for retry, and after recovery the subscription is ended
- **VERIFIED BY**: `promotion` `internal/store` `TestEraseUserMonetizationRollsBack`

#### Scenario: An erased seller's plan is never renewed on the real stack
- **GIVEN** a funded seller subscribed to `plan_pro` through the gateway
- **WHEN** a `UserErased` event for that seller is consumed, the old period end is brought forward and the sweep runs
- **THEN** the seller's `GetMySubscription` is empty, `GetEntitlements` returns FREE and the seller's ledger holds exactly one SUBSCRIPTION_FEE of -199000
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/erasure_monetization_test.go` `TestEraseUserSubscriptionNotDueForRenewal`

### Requirement: A plan charge is recorded before it is sent

Before `ChargeSellerFee` is called, by `Subscribe` or by the renewal sweep, the system SHALL commit a charge attempt on the seller's subscription row: plan id, period (`period_seq+1`) and amount. The charge SHALL use the recorded plan, period and amount. The attempt SHALL be removed when the term starts or when the charge returns FAILED_PRECONDITION, and SHALL be kept after any other error. A repeated charge of the same plan, period and amount SHALL replay the same key.

When an open attempt for the next period differs from the wanted charge (another plan, another price, or no charge at all because `Subscribe` names the current plan, a lower one or FREE, or because the sweep finds renewal off or a FREE target), `Subscribe` and the sweep SHALL first ask `payment` whether the attempt's key is booked, without booking anything:
- booked: the paid plan's term SHALL start without a new charge. `Subscribe` SHALL return that subscription, and SHALL record the requested plan as pending when its tier is lower than the paid one. The sweep SHALL keep `auto_renew` and a pending plan other than the paid one.
- not booked: the attempt SHALL be replaced or removed, and the wanted action SHALL proceed.
- unknown: `Subscribe` SHALL return UNAVAILABLE, send no charge and change nothing; the sweep SHALL treat it as a transient error.

`Cancel` SHALL leave the attempt for the sweep.

#### Scenario: Choosing a higher plan after a lost response resumes the paid plan
- **WHEN** the fee of `Subscribe(plan_pro)` was booked but the reply or the commit was lost, and the seller calls `Subscribe(plan_premium)`
- **THEN** the response is an ACTIVE PRO subscription, the wallet holds one SUBSCRIPTION_FEE of 199000, and only a further `Subscribe(plan_premium)` charges 499000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeOtherPlanAfterLostReplyResumesPaidPlan`, `TestSubscribeOtherPlanAfterLostCommitResumesPaidPlan`

#### Scenario: Choosing a lower plan after a lost response keeps the paid plan and defers the lower one
- **WHEN** the fee of `Subscribe(plan_premium)` was booked but the reply was lost, and the seller calls `Subscribe(plan_pro)`
- **THEN** the subscription is ACTIVE PREMIUM with pending plan PRO and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeLowerPlanAfterLostReplyDefersIt`

#### Scenario: Keeping or lowering the plan after a lost upgrade response starts the paid plan
- **WHEN** the PREMIUM upgrade fee of a PRO seller was booked but the reply was lost, and the seller calls `Subscribe(plan_pro)` or `Subscribe(plan_free)`
- **THEN** the subscription is ACTIVE PREMIUM with the requested plan pending, and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeWithoutChargeAfterLostUpgradeReplyResumesPaidPlan`, `TestSubscribeFreeAfterLostFirstReplyResumesPaidPlan`

#### Scenario: Keeping the plan after an upgrade that was never booked removes the attempt
- **WHEN** the PREMIUM upgrade of a PRO seller failed before `payment` booked a fee, and the seller calls `Subscribe(plan_pro)`
- **THEN** while `payment` is unavailable the call returns UNAVAILABLE, and afterwards PRO stays ACTIVE with no fee and no open attempt
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeWithoutChargeRemovesUnbookedAttempt`

#### Scenario: Choosing another plan after a charge that was never booked charges only the new plan
- **WHEN** `Subscribe(plan_pro)` failed before `payment` booked a fee and the seller calls `Subscribe(plan_premium)`
- **THEN** the subscription is ACTIVE PREMIUM and the wallet holds one SUBSCRIPTION_FEE of 499000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeOtherPlanAfterUnbookedAttemptReplacesIt`

#### Scenario: Another plan is refused while the first charge cannot be checked
- **WHEN** the reply for PRO was lost and `payment` is unavailable while the seller calls `Subscribe(plan_premium)`
- **THEN** the call returns UNAVAILABLE and no charge for PREMIUM is sent
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeOtherPlanRefusedWhileOutcomeUnknown`

#### Scenario: A price change after a lost response does not lose the paid plan
- **WHEN** the fee of `Subscribe(plan_pro)` was booked at 199000, the reply was lost, the catalog price changes and the seller retries
- **THEN** PRO is ACTIVE and the wallet holds one SUBSCRIPTION_FEE of 199000
- **VERIFIED BY**: `promotion` `internal/subscription` `TestSubscribeRetryAfterPriceChangeKeepsPaidPlan`

#### Scenario: A downgrade chosen after a lost renewal response does not charge twice
- **WHEN** the PREMIUM renewal fee was booked but the reply was lost, the seller subscribes to PRO, and the sweep runs again
- **THEN** `Subscribe` renews PREMIUM for one term with pending plan PRO, the sweep changes nothing and the wallet holds one fee of 499000 for the period
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepPlanChangeAfterLostReplyKeepsPaidPlan`

#### Scenario: A cancel after a lost renewal response keeps the paid term
- **WHEN** the PRO renewal fee was booked but the reply was lost, the seller cancels, and the sweep runs again
- **THEN** the paid term is ACTIVE with `auto_renew` false, and at its end the status is `cancelled` with no further fee
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepCancelAfterLostReplyKeepsPaidTerm`

#### Scenario: Renewal after an upgrade whose response was lost applies the upgrade
- **WHEN** a PRO seller's PREMIUM upgrade fee was booked but the reply was lost, and the PRO period ends
- **THEN** the sweep starts a PREMIUM term and no PRO fee is charged
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepAppliesUpgradePaidWithLostReply`

#### Scenario: Renewal replaces an attempt that was never booked
- **WHEN** a PRO seller's PREMIUM upgrade was never booked and the PRO period ends
- **THEN** the sweep renews PRO with one fee of 199000
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepReplacesUnbookedAttempt`

#### Scenario: A price change after a lost renewal response does not lapse the seller
- **WHEN** the PRO renewal fee was booked at 199000, the reply was lost, the price changes and the sweep runs after the retry window
- **THEN** the paid term is ACTIVE and the wallet holds one fee of 199000
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweepPriceChangeAfterLostReplyDoesNotLapse`

#### Scenario: A renewal that lapsed after a lost response is resumed by the next subscribe
- **WHEN** the PRO renewal fee was booked, every later attempt failed until the seller lapsed, and the seller calls `Subscribe(plan_premium)`
- **THEN** the paid PRO term is ACTIVE and no second fee is charged
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSubscribeOtherPlanAfterLapsedPaidRenewalResumesIt`

### Requirement: promotion knows the account status of a user

`promotion` SHALL consume `UserStatusChanged` from `identity.events` in the group `promotion.account-status`, from the beginning of the topic, with the dead-letter topic `identity.events.promotion-status.dlq`, and SHALL store status, end and `changed_at` per user in `promotion_account_status`, under the seller lock of the renewal. An event whose `changed_at` is not newer than the stored one SHALL change nothing. A status `active` or `restricted` SHALL block neither a renewal nor an ad. An event without a user id or `changed_at` SHALL go to the dead-letter topic.

#### Scenario: Account status: The newest event wins
- **WHEN** a ban of 10:00 is consumed, then a suspension of 09:00, then the ban again
- **THEN** the stored status is banned with the time 10:00
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestTheNewestAccountStatusWins`

#### Scenario: Account status: A ban sent before the first start is applied
- **WHEN** a ban is in the topic before the consumer group exists and the service starts
- **THEN** the status is stored
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/account_status_kafka_test.go` `TestABanBeforeTheFirstStartIsApplied`

#### Scenario: Account status: A malformed event is dead-lettered
- **WHEN** a `UserStatusChanged` without a user id is consumed
- **THEN** it is in `identity.events.promotion-status.dlq` and the next event is applied
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/account_status_test.go` `TestAMalformedStatusEventIsPermanent`

### Requirement: The plan catalogue stores no sentence

The table of the seller plans SHALL hold typed values only: it SHALL have no column for a sentence that describes a plan.

#### Scenario: A sentence for a plan is refused
- **WHEN** a sentence is written for a plan
- **THEN** the database refuses the unknown column
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/migration_test.go` `TestThePlanTableHoldsNoSentence`
