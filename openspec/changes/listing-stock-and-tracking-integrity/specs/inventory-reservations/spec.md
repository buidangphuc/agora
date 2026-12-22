## ADDED Requirements

### Requirement: Only a published listing can be reserved

`ReserveStock` with a new `reservation_id` SHALL succeed only when the listing's status is `published`; any other status (`draft`, `pending_review`, `rejected`, `banned`, `held`) SHALL fail `FAILED_PRECONDITION` with stock unchanged and no reservation row. The status SHALL be read under a row lock held until the reservation commits, so a ban or unpublish committed before the reservation's decrement is seen. A retry of an existing `reservation_id` with the same listing, variant and quantity SHALL stay a no-op whatever the listing's status now is. The held-listing rules of `seller-enforcement-hold` are a subset of this rule.

#### Scenario: A non-published listing cannot be reserved
- **GIVEN** five listings with stock 5 in status `draft`, `pending_review`, `rejected`, `banned` and `held`
- **WHEN** the order service reserves 1 unit of each with a new reservation id
- **THEN** each call fails `FAILED_PRECONDITION`, every stock stays 5 and no reservation row exists
- **VERIFIED BY**: team-domain `internal/store` `TestPG_ReserveStockIdempotent_NonPublishedRefused`

#### Scenario: A published listing is reserved
- **WHEN** the order service reserves 2 units of a published listing with stock 5
- **THEN** the call succeeds and the stock is 3
- **VERIFIED BY**: team-domain `internal/rpc` `TestReserveStock_Success`

#### Scenario: A retry after the listing left published stays a no-op
- **GIVEN** an active reservation R of 2 units on a published listing, and the listing is then banned
- **WHEN** the order service retries `ReserveStock` with R and the same listing and quantity
- **THEN** the call succeeds and the stock is unchanged by the retry
- **VERIFIED BY**: team-domain `internal/store` `TestPG_ReserveStockIdempotent_NonPublishedExistingIDNoop`

#### Scenario: A ban committed first wins over a concurrent reserve
- **WHEN** a ban of a published listing and a reserve of it run concurrently
- **THEN** either the reserve completes before the ban, or it fails `FAILED_PRECONDITION`, and no reservation exists on a banned listing that was created after the ban committed
- **VERIFIED BY**: team-domain `internal/store` `TestPG_ReserveRacingBanNeverReservesBannedListing`

#### Scenario: Reserve stays service-only
- **WHEN** a user principal calls `ReserveStock` on a published listing
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: team-domain `internal/rpc` `TestReserveStock_UserPrincipalDenied`
