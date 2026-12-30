## MODIFIED Requirements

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

## ADDED Requirements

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
