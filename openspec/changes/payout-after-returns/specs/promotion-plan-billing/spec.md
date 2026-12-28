## MODIFIED Requirements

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
