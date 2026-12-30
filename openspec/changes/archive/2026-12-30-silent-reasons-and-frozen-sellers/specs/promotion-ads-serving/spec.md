## MODIFIED Requirements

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
