## MODIFIED Requirements

### Requirement: Storefront featured ids are capped by featured_listings

`UpsertStorefront` SHALL reject a write whose `featured_listing_ids` count exceeds the seller's `featured_listings` entitlement with `RESOURCE_EXHAUSTED` and reason `PLAN_FEATURED_LIMIT`; the plan value SHALL replace any fixed limit of 6. A count equal to the cap SHALL be accepted. An already stored storefront SHALL NOT be rewritten when the cap later drops. `SetFeaturedListings`, which the shop screens use, SHALL follow the same cap and the same rules for a plan that cannot be read.

#### Scenario: Featured ids above the plan cap are rejected
- **GIVEN** a seller on PRO (featured_listings 5)
- **WHEN** the seller upserts a storefront with 6 featured_listing_ids
- **THEN** the call returns RESOURCE_EXHAUSTED with reason PLAN_FEATURED_LIMIT and the stored storefront is unchanged
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontFeaturedAbovePlanCapRejected`

#### Scenario: Featured ids equal to the cap are accepted
- **GIVEN** a seller on PRO (featured_listings 5)
- **WHEN** the seller upserts a storefront with 5 featured_listing_ids
- **THEN** the call succeeds and the storefront stores 5 ids
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontFeaturedAtPlanCapAccepted`

#### Scenario: Plan cap overrides the fixed limit of 6
- **GIVEN** a seller on PREMIUM (featured_listings 50)
- **WHEN** the seller upserts a storefront with 9 featured_listing_ids
- **THEN** the call succeeds and the storefront stores 9 ids
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontFeaturedPlanCapOverridesFixedLimit`

#### Scenario: FREE seller cannot feature listings
- **GIVEN** a seller on FREE (featured_listings 0)
- **WHEN** the seller upserts a storefront with 1 featured_listing_id
- **THEN** the call returns RESOURCE_EXHAUSTED with reason PLAN_FEATURED_LIMIT, and an upsert with 0 featured ids succeeds
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontFreeSellerCannotFeature`

#### Scenario: Another seller's storefront cannot be written through the cap path
- **GIVEN** seller B on PREMIUM and a storefront body whose seller_id is seller A's id
- **WHEN** seller B upserts it with 3 featured_listing_ids
- **THEN** the stored storefront belongs to B, the cap used is B's plan, and A's storefront is not changed
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontCapUsesPrincipalNotBodySeller`

#### Scenario: Storefront write fails closed
- **GIVEN** the entitlement upstream is unreachable
- **WHEN** a seller upserts a storefront with 1 featured_listing_id
- **THEN** the call returns UNAVAILABLE and the stored storefront is unchanged
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontFeaturedFailsClosed`

#### Scenario: Storefront without featured ids does not need the plan
- **GIVEN** the entitlement upstream is unreachable
- **WHEN** a seller upserts a storefront with 0 featured_listing_ids
- **THEN** the call succeeds
- **VERIFIED BY**: `listing` `internal/listing` `TestStorefrontWithoutFeaturedIgnoresEntitlements`
