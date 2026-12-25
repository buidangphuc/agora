## MODIFIED Requirements

### Requirement: A click charges the campaign's bid once and burns the budget

`RecordAdClick` SHALL be callable without a principal. Only a signed-in buyer SHALL cost money, and at most once per campaign and Vietnam day. For a
valid, unexpired, unconsumed token of a campaign that can pay, the call SHALL in one transaction mark the token consumed and return `listing_id`, and:
for the first click of a signed-in user on the campaign that day it SHALL add the bid to `spent`, add 1 to `clicks` and return `charged = true`; for an
anonymous click and for a further click of that user on the same day it SHALL add 1 to `unbilled_clicks` and return `charged = false`. The budget check
and update SHALL be a single compare-and-set so `spent` never exceeds `budget` under concurrent clicks. IF remaining budget after the charge is below
the bid, THEN the campaign SHALL become `PAUSED_BUDGET` in the same transaction. A token that is unknown SHALL fail with `NOT_FOUND`.

`promotion` SHALL remember who clicked only as `ad_click_days(campaign_id, day, clicker_key)`, where `clicker_key` is the SHA-256 of the campaign id and
the user id. No log line and no response SHALL hold the key or the user id.

#### Scenario: First click charges the bid
- **WHEN** a signed-in buyer records a click for a fresh token of a campaign with bid 800, budget 5000, spent 0
- **THEN** the response has charged true and the listing id, and the campaign reads spent 800 and clicks 1
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickChargesBidOnce`

#### Scenario: Replaying the token charges nothing
- **WHEN** the same token is clicked a second time
- **THEN** the response has charged false and the listing id, and spent and clicks are unchanged
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickReplayChargesNothing`

#### Scenario: Expired token charges nothing
- **WHEN** a token is clicked 31 minutes after it was issued
- **THEN** the response has charged false and the listing id, and spent is unchanged
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickExpiredChargesNothing`

#### Scenario: Unknown token is not found
- **WHEN** a caller records a click with a token that was never issued
- **THEN** the call fails with NOT_FOUND and no row changes
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickUnknownTokenNotFound`

#### Scenario: Empty token is invalid
- **WHEN** a caller records a click with an empty impression_token
- **THEN** the call fails with INVALID_ARGUMENT
- **VERIFIED BY**: `promotion` `internal/rpc` `TestRecordAdClickEmptyTokenInvalid`

#### Scenario: A seller clicking their own ad is not charged
- **WHEN** the principal whose id equals the campaign's seller records a click with a fresh token
- **THEN** the response has charged false, spent is unchanged and the token is still unconsumed
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickOwnSellerNotCharged`

#### Scenario: Another seller or a buyer clicking is charged
- **WHEN** a signed-in user who is not the campaign's seller records a click with a fresh token
- **THEN** the response has charged true
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickOtherPrincipalCharged`

#### Scenario: The last affordable click pauses the campaign
- **WHEN** a campaign with bid 800, budget 1000 and spent 0 takes its first click
- **THEN** the click is charged, spent is 800 and status is PAUSED_BUDGET
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickExhaustsBudgetPauses`

#### Scenario: A click on a campaign that can no longer pay charges nothing
- **WHEN** a token is clicked after its campaign became PAUSED_BUDGET or paused
- **THEN** the response has charged false and the listing id, and spent is unchanged
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestRecordClickPausedCampaignNotCharged`

#### Scenario: Concurrent clicks never overspend
- **WHEN** 20 concurrent clicks of 20 buyers on 20 distinct tokens hit a campaign with bid 500 and budget 2000 against a real database
- **THEN** exactly 4 report charged true, spent equals 2000 and the campaign is PAUSED_BUDGET
- **VERIFIED BY**: `promotion` `internal/store` `TestConcurrentClicksNeverOverspend`

#### Scenario: Concurrent clicks on one token charge once
- **WHEN** 10 concurrent clicks use the same token against a real database
- **THEN** exactly one reports charged true and spent equals one bid
- **VERIFIED BY**: `promotion` `internal/store` `TestConcurrentClicksSameTokenChargeOnce`

#### Scenario: A failed charge rolls the token back
- **WHEN** the campaign update fails with a database error after the token was marked consumed
- **THEN** the call returns UNAVAILABLE and the token is still unconsumed
- **VERIFIED BY**: `promotion` `internal/store` `TestRecordClickRollsBackOnChargeFailure`

#### Scenario: Click and budget burn end to end
- **WHEN** a guest clicks a served sponsored slot, and then a signed-in buyer clicks two served slots of the campaign on one day (e2e, real stack)
- **THEN** each click opens the listing, and the seller's campaign shows spent equal to one bid and two free clicks
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/buyer_sponsored_slots.feature` `Click charges the campaign once and opens the listing`; `contexts/growth/promotion/internal/sponsored/sponsored_serving_test.go` `TestListSlotsLimitBounds`, `TestListSlotsHomeIgnoresCategory`; `contexts/growth/promotion/internal/rpc/sponsored_slots_test.go` `TestListSponsoredSlotsPublicAndMinimal`; `apps/buyer/src/lib/gateway/promotion.test.ts` `listSponsoredSlotSet maps slots`; `contexts/growth/promotion/internal/store/sponsored_serving_test.go` `TestServeInsertsTokensAndCountsImpressions`; `contexts/growth/promotion/internal/store/sponsored_click_test.go` `TestConcurrentClicksSameTokenChargeOnce`

#### Scenario: Budget exhaustion stops serving end to end
- **WHEN** clicks burn a campaign's budget below its bid (e2e, real stack)
- **THEN** the next ListSponsoredSlots for its category no longer contains the listing
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/sponsored_click_test.go` `TestConcurrentClicksNeverOverspend`

#### Scenario: Clicks of logged-out visitors cost nothing
- **WHEN** 20 anonymous clicks on 20 fresh tokens hit a campaign with bid 500 against a real database
- **THEN** none is charged, spent and clicks stay 0, unbilled_clicks is 20 and every token is consumed
- **VERIFIED BY**: `promotion` `internal/store` `TestAnonymousClicksCostNothing`

#### Scenario: One buyer costs one bid per campaign and day
- **WHEN** one buyer clicks 5 fresh tokens of a campaign at the same time, and one more after midnight in Vietnam
- **THEN** the first day costs one bid and counts 4 free clicks, and the click after midnight costs a second bid
- **VERIFIED BY**: `promotion` `internal/store` `TestOneBuyerCostsOneBidPerDay`

#### Scenario: Two buyers cost two bids
- **WHEN** two buyers each click one fresh token of a campaign on one day
- **THEN** both clicks are charged
- **VERIFIED BY**: `promotion` `internal/store` `TestTwoBuyersCostTwoBids`

#### Scenario: The stored key names no user
- **WHEN** the table `ad_click_days` is read after a charged click of `buyer-1`
- **THEN** its columns are `campaign_id`, `clicker_key` and `day`, the key has 64 hexadecimal characters, and the same user has another key in another campaign
- **VERIFIED BY**: `promotion` `internal/store` `TestClickKeyNamesNoUser`

### Requirement: Old impression rows are purged

The `promotion` sweeper SHALL delete `ad_impressions` rows whose `created_at` is older than 30 days, in batches of at most 100 per statement, and SHALL leave newer rows and all `ad_campaigns` counters untouched. It SHALL delete `ad_click_days` rows whose day is more than 2 days before the
current Vietnam day.

#### Scenario: Rows older than 30 days are deleted
- **WHEN** the sweeper runs with rows aged 31 days and 29 days
- **THEN** the 31-day row is deleted and the 29-day row remains
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweeperPurgesOldImpressions`

#### Scenario: Purge failure does not stop the voucher sweep
- **WHEN** the impression delete fails with a database error during a sweep
- **THEN** the sweep logs the error, the timed-out voucher issuance still completes and the next tick retries
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweeperPurgeFailureDoesNotBlockVouchers`

#### Scenario: Click days older than two days are deleted
- **WHEN** the sweeper runs with click days of 3 days ago, 2 days ago and today
- **THEN** only the row of 3 days ago is deleted
- **VERIFIED BY**: `promotion` `internal/consumer` `TestSweeperPurgesOldClickDays`
