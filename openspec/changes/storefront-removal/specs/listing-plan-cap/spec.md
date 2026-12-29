## ADDED Requirements

### Requirement: Featured products are capped by featured_listings

`SetFeaturedListings` SHALL reject a list whose count exceeds the owner's `featured_listings` entitlement with `RESOURCE_EXHAUSTED` and reason `PLAN_FEATURED_LIMIT`; the plan value SHALL replace any fixed limit of 6, and `-1` means no limit. A count equal to the cap SHALL be accepted. A stored list SHALL NOT be rewritten when the cap later drops. WHEN the plan cannot be read, a list that is not empty SHALL be refused with `UNAVAILABLE`; an empty list SHALL NOT need the plan.

#### Scenario: Featured ids above the plan cap are rejected
- **GIVEN** a seller whose plan allows 5 featured listings
- **WHEN** the seller sets 6 featured products
- **THEN** the call is refused with the plan limit and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedPlanCap`

#### Scenario: Featured ids equal to the cap are accepted
- **GIVEN** a seller whose plan allows 5 featured listings
- **WHEN** the seller sets 5 featured products
- **THEN** 5 ids are stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedPlanCap`

#### Scenario: Plan cap overrides the fixed limit of 6
- **GIVEN** a seller whose plan allows 50 featured listings
- **WHEN** the seller sets 9 featured products
- **THEN** 9 ids are stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedPlanCap`

#### Scenario: FREE seller cannot feature listings
- **GIVEN** a seller whose plan allows 0 featured listings
- **WHEN** the seller sets 1 featured product
- **THEN** the call is refused with the plan limit and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedPlanCap`

#### Scenario: Another seller cannot use the cap path
- **GIVEN** a shop of seller A
- **WHEN** seller B sets featured products of that shop
- **THEN** the call is refused, no plan is read and nothing is stored; the plan of A is read for a call of A
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedPlanIsTheOwners`

#### Scenario: Featured write fails closed
- **GIVEN** the entitlement upstream is unreachable
- **WHEN** the owner sets 1 featured product
- **THEN** the call is unavailable and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedFailsClosed`

#### Scenario: Clearing the featured products does not need the plan
- **GIVEN** the entitlement upstream is unreachable
- **WHEN** the owner sets an empty list
- **THEN** the call succeeds without reading the plan
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestFeaturedFailsClosed`

## REMOVED Requirements

### Requirement: Storefront featured ids are capped by featured_listings

**Reason**: The requirement is restated without the removed RPCs.
**Migration**: Replaced by "Featured products are capped by featured_listings".
