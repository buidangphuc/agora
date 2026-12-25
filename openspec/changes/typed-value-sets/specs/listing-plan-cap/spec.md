## MODIFIED Requirements

### Requirement: CreateListing enforces the seller plan's max_listings

`CreateListing` SHALL read `plan_limits.max_listings` for the authenticated seller from `SubscriptionService.GetEntitlements` and SHALL reject the create with `RESOURCE_EXHAUSTED` and `ErrorInfo.Reason = "PLAN_LISTING_LIMIT"` when the seller's total listing count, across every status, is greater than or equal to the cap. An allowance with `unlimited` true SHALL mean no cap. The count and the insert SHALL run in one transaction serialised per seller, so concurrent creates never exceed the cap.

#### Scenario: FREE seller at the cap is rejected
- **GIVEN** a seller on FREE (max_listings 10) who owns 10 listings of mixed statuses
- **WHEN** the seller calls CreateListing for an 11th
- **THEN** the call returns RESOURCE_EXHAUSTED with reason PLAN_LISTING_LIMIT and the seller still owns exactly 10 listings
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateRejectedAtPlanCap`

#### Scenario: Create just under the cap succeeds
- **GIVEN** a seller on FREE who owns 9 listings
- **WHEN** the seller calls CreateListing
- **THEN** the call succeeds and the seller owns exactly 10 listings
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateAllowedBelowPlanCap`

#### Scenario: Every status counts toward the cap
- **GIVEN** a seller on FREE who owns 4 published, 3 draft, 2 hidden and 1 sold-out listing
- **WHEN** the seller calls CreateListing
- **THEN** the call returns RESOURCE_EXHAUSTED with reason PLAN_LISTING_LIMIT
- **VERIFIED BY**: `listing` `internal/store` `TestCountSellerListingsAllStatuses`

#### Scenario: Unlimited plan is never blocked
- **GIVEN** a seller whose entitlements report an unlimited `max_listings` and who owns 600 listings
- **WHEN** the seller calls CreateListing
- **THEN** the call succeeds
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateUnlimitedPlanNeverBlocked`

#### Scenario: Concurrent creates cannot overshoot the cap
- **GIVEN** a seller on FREE who owns 8 listings against a real database
- **WHEN** 6 CreateListing calls for that seller run concurrently
- **THEN** exactly 2 succeed, 4 return RESOURCE_EXHAUSTED and the seller owns exactly 10 listings
- **VERIFIED BY**: `listing` `internal/store` `TestConcurrentCreatesRespectPlanCap`

#### Scenario: Cap is evaluated for the caller's own seller id
- **GIVEN** seller A on FREE at the cap and seller B on FREE with 0 listings
- **WHEN** seller B calls CreateListing with a body whose seller_id is A's id
- **THEN** the call succeeds, the listing is owned by B and A's count is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateCapUsesPrincipalNotBodySeller`

#### Scenario: Caller without listing.write is refused before any entitlement call
- **WHEN** a principal lacking the `listing.write` scope calls CreateListing
- **THEN** the call returns PERMISSION_DENIED and the entitlement port is called 0 times
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateWithoutScopeSkipsEntitlementLookup`

### Requirement: Plan lookup failure fails closed

When `promotion` cannot be reached, times out, or returns a response that lacks the required limit key or carries a non-integer value, `CreateListing` and the storefront featured-ids write SHALL return `UNAVAILABLE`, SHALL insert or change nothing, and SHALL NOT treat the failure as unlimited. Reads, updates and deletes of listings SHALL NOT depend on `promotion`.

#### Scenario: promotion down blocks create
- **GIVEN** the entitlement upstream returns a connection error
- **WHEN** a seller with 0 listings calls CreateListing
- **THEN** the call returns UNAVAILABLE and zero listings and zero outbox rows are written
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateFailsClosedWhenPromotionUnavailable`

#### Scenario: Upstream timeout blocks create
- **GIVEN** the entitlement upstream does not answer within the 2 s timeout
- **WHEN** a seller calls CreateListing
- **THEN** the call returns UNAVAILABLE within 3 s and nothing is written
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateFailsClosedOnUpstreamTimeout`

#### Scenario: Malformed limits are not unlimited
- **GIVEN** the entitlement response has no `max_listings` allowance, or a negative count
- **WHEN** a seller calls CreateListing
- **THEN** the call returns UNAVAILABLE and nothing is written
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateFailsClosedOnMalformedLimits`

#### Scenario: Update, delete and read work while promotion is down
- **GIVEN** the entitlement upstream is unreachable and a seller owns 12 listings
- **WHEN** the seller updates one, deletes one and lists their listings
- **THEN** all three calls succeed and the entitlement port is called 0 times
- **VERIFIED BY**: `listing` `internal/rpc` `TestNonCreatePathsIgnoreEntitlements`
