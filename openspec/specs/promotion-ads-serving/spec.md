# promotion-ads-serving Specification

## Purpose
Defines how `promotion` serves sponsored slots by placement, category and bid, issues single-use impression tokens, charges a campaign's bid once per click against its budget, and how the gateway exposes the anonymous slot and click calls.

## Requirements

### Requirement: Ad campaign creation enforces the minimum bid and records the category

`CreateAdCampaign` SHALL reject a bid below `MIN_AD_BID` (default 500 VND) and a budget below the bid with `INVALID_ARGUMENT`, and SHALL store on the campaign the `category_id` of the listing as returned by the ownership lookup. A campaign SHALL start ACTIVE with `spent`, `impressions` and `clicks` equal to 0. The seller who owns the listing SHALL be the only non-admin caller able to create it.

#### Scenario: Bid at the minimum is accepted
- **WHEN** a seller creates a campaign for their own listing in category C with bid 500 and budget 5000
- **THEN** the campaign is ACTIVE, has category_id C, spent 0, impressions 0 and clicks 0
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestCreateAdCampaignMinBidAccepted`

#### Scenario: Bid below the minimum is rejected
- **WHEN** a seller creates a campaign with bid 499
- **THEN** the call fails with INVALID_ARGUMENT and no campaign row is written
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestCreateAdCampaignBelowMinBidRejected`

#### Scenario: Budget below the bid is rejected
- **WHEN** a seller creates a campaign with bid 1000 and budget 999
- **THEN** the call fails with INVALID_ARGUMENT and no campaign row is written
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestCreateAdCampaignBudgetBelowBidRejected`

#### Scenario: Another seller cannot advertise the listing
- **WHEN** a seller creates a campaign for a listing owned by another seller
- **THEN** the call fails with PERMISSION_DENIED and no campaign row is written
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestCreateAdCampaignForeignListingDenied`

### Requirement: Sponsored slots are served by placement, category and bid

`ListSponsoredSlots` SHALL accept `placement` `search` or `home`, an optional `category_id` and a `limit` of 1 to 4 (0 means 2). It SHALL consider only campaigns that are ACTIVE with `budget - spent >= bid` and whose seller is neither banned nor in a suspension that has not reached its end, SHALL rank them by bid descending then by oldest campaign first, SHALL return at most one slot per listing (the best campaign of that listing) and at most `limit` slots. For `search` only campaigns whose stored category equals `category_id` SHALL qualify and an empty `category_id` SHALL return no slots; for `home` every category qualifies. An unknown placement or a `limit` outside 0..4 SHALL fail with `INVALID_ARGUMENT`. The response SHALL NOT expose seller id, bid or budget.

#### Scenario: Search serves the best two campaigns of the category
- **WHEN** an anonymous caller lists placement search, category C, limit 2 and C has three ACTIVE campaigns with bids 900, 700 and 500
- **THEN** the response has two slots, for the bid 900 and bid 700 campaigns in that order
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsSearchRanksByBidInCategory`

#### Scenario: Equal bids favour the oldest campaign
- **WHEN** two ACTIVE campaigns in category C have bid 800 and the first was created earlier
- **THEN** the older campaign's slot is returned first
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsTieBreaksOldestFirst`

#### Scenario: Other categories are excluded from search
- **WHEN** an anonymous caller lists placement search for category C and the only higher-bid campaign is in category D
- **THEN** no slot for the category D listing is returned
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsSearchExcludesOtherCategory`

#### Scenario: Search without a category returns no slots
- **WHEN** an anonymous caller lists placement search with an empty category_id while ACTIVE campaigns exist
- **THEN** the response has zero slots
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsSearchRequiresCategory`

#### Scenario: Home serves across categories
- **WHEN** an anonymous caller lists placement home, limit 2, with ACTIVE campaigns in three categories
- **THEN** the two highest-bid campaigns are returned regardless of category
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsHomeIgnoresCategory`

#### Scenario: A listing with two campaigns appears once
- **WHEN** one listing has ACTIVE campaigns with bids 900 and 600 and other listings qualify
- **THEN** the listing appears once, on its bid 900 campaign
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsDedupesListing`

#### Scenario: Paused, budget-exhausted and ended campaigns are not served
- **WHEN** campaigns exist that are PAUSED, PAUSED_BUDGET, ENDED, or ACTIVE with budget - spent below bid
- **THEN** none of them appears in the response
- **VERIFIED BY**: `promotion` `internal/store` `TestListServableExcludesNonServable`

#### Scenario: Limit boundary
- **WHEN** a caller passes limit 4 with six eligible campaigns, then limit 5
- **THEN** the first call returns four slots and the second fails with INVALID_ARGUMENT
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsLimitBounds`

#### Scenario: Unknown placement is rejected
- **WHEN** a caller passes placement "sidebar"
- **THEN** the call fails with INVALID_ARGUMENT
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsUnknownPlacementRejected`

#### Scenario: Slots expose no seller or money data
- **WHEN** an anonymous caller lists placement home
- **THEN** each slot carries only listing_id, campaign_id and impression_token, and the call needs no principal
- **VERIFIED BY**: `promotion` `internal/rpc` `TestListSponsoredSlotsPublicAndMinimal`

#### Scenario: Legacy caller without placement keeps the old answer
- **WHEN** a caller sends only context_str and no placement
- **THEN** listing_ids holds up to 50 distinct listing ids by bid descending, slots is empty and no impression is recorded
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestListSlotsLegacyContextOnly`

#### Scenario: Served slots are visible end to end
- **WHEN** a buyer searches a category in which a seller has an ACTIVE campaign (e2e, real stack)
- **THEN** the gateway answers ListSponsoredSlots with that listing in a slot carrying a non-empty impression_token
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/buyer_sponsored_slots.feature` `Click charges the campaign once and opens the listing`; `contexts/growth/promotion/internal/sponsored/sponsored_serving_test.go` `TestListSlotsLimitBounds`, `TestListSlotsHomeIgnoresCategory`; `contexts/growth/promotion/internal/rpc/sponsored_slots_test.go` `TestListSponsoredSlotsPublicAndMinimal`; `apps/buyer/src/lib/gateway/promotion.test.ts` `listSponsoredSlotSet maps slots`; `contexts/growth/promotion/internal/store/sponsored_serving_test.go` `TestServeInsertsTokensAndCountsImpressions`; `contexts/growth/promotion/internal/store/sponsored_click_test.go` `TestConcurrentClicksSameTokenChargeOnce`

#### Scenario: Ads of a banned or suspended seller give their slot away
- **WHEN** the two highest bids of a category belong to a banned and a suspended seller, and a third seller has a lower bid
- **THEN** only the third is served, for the slots and for the legacy answer, and the suspended seller is served again after the end of the suspension
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/account_status_pg_test.go` `TestAdsOfABlockedSellerGiveTheirSlotAway`

### Requirement: Every served slot carries a single-use impression token

For each slot returned, `ListSponsoredSlots` SHALL persist one `ad_impressions` row (random opaque token, campaign id, listing id, `expires_at` = now + 30 minutes, no caller identity, IP or session) and SHALL increment the campaign's `impressions` by 1. Tokens SHALL be unguessable (at least 128 bits). A response with zero slots SHALL write nothing.

#### Scenario: Serving records one impression per slot
- **WHEN** a call returns two slots
- **THEN** two distinct tokens exist in ad_impressions expiring 30 minutes after creation and each campaign's impressions rose by 1
- **VERIFIED BY**: `promotion` `internal/store` `TestServeInsertsTokensAndCountsImpressions`

#### Scenario: Empty result writes nothing
- **WHEN** a call finds no eligible campaign
- **THEN** zero ad_impressions rows are inserted and no counter changes
- **VERIFIED BY**: `promotion` `internal/sponsored` `TestServeEmptyWritesNothing`

#### Scenario: A failed token insert fails the call without counting
- **WHEN** the batched token insert fails with a database error
- **THEN** the call returns UNAVAILABLE, no slot is returned and no impressions counter changed
- **VERIFIED BY**: `promotion` `internal/store` `TestServeRollsBackOnInsertFailure`

#### Scenario: The stored row holds no buyer data
- **WHEN** the ad_impressions schema is inspected after the migration
- **THEN** its columns are exactly token, campaign_id, listing_id, created_at, expires_at and clicked_at
- **VERIFIED BY**: `promotion` `internal/store` `TestAdImpressionsSchemaHoldsNoBuyerData`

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

### Requirement: The gateway exposes the anonymous click and slot calls without ad logic

`gateway` SHALL forward `SponsoredService.RecordAdClick` and `SponsoredService.ListSponsoredSlots` for callers without credentials and with a valid buyer, forwarding the resolved principal and applying no ad logic or scope check. A request with a malformed bearer token SHALL be answered `UNAUTHENTICATED` and not forwarded as anonymous.

#### Scenario: Anonymous caller reaches RecordAdClick
- **WHEN** a request without credentials calls RecordAdClick through the gateway with a valid token
- **THEN** the gateway forwards it and the answer is not 401 or 403
- **VERIFIED BY**: `gateway` `internal/edge` `TestRecordAdClickForwardsAnonymous`

#### Scenario: A logged-in buyer's principal is forwarded
- **WHEN** a logged-in buyer calls RecordAdClick through the gateway
- **THEN** the upstream request carries that buyer's principal
- **VERIFIED BY**: `gateway` `internal/edge` `TestRecordAdClickForwardsPrincipal`

#### Scenario: Malformed bearer token is rejected
- **WHEN** a request with a malformed bearer token calls RecordAdClick through the gateway
- **THEN** the gateway answers HTTP 401 and does not call `promotion`
- **VERIFIED BY**: `gateway` `internal/edge` `TestRecordAdClickRejectsBadBearer`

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

### Requirement: Sponsored slots read the typed placement

`ListSponsoredSlots` SHALL use `ad_placement` when it is set and `placement` otherwise, and SHALL answer `INVALID_ARGUMENT` for an unknown `ad_placement`.

#### Scenario: Flash refusal: The typed placement of sponsored slots wins
- **WHEN** a caller lists sponsored slots with `ad_placement` set, with or without another `placement`
- **THEN** the slots are those of `ad_placement`, and an unknown value is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_placement_test.go` `TestListSponsoredSlotsReadsTheTypedPlacement`
