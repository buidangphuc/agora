## ADDED Requirements

### Requirement: Stock is written only through an explicit signed delta

`ListingService.UpdateListing` SHALL change the stock of the base listing only when `stock_delta` is non-zero, by adding it to the stored stock inside the update's transaction with one conditional statement (`stock = stock + delta` where the result is at least 0, computed in 64 bits). `Listing.stock` in the request SHALL be ignored for an existing listing, so an edit of title, price or any other field never writes stock. A delta that would leave stock below 0, which includes taking units held by active reservations because reserve already subtracts them from stock, SHALL fail the whole update with `FAILED_PRECONDITION` and write nothing (no row change, no outbox row). A result above 2147483647 SHALL fail `INVALID_ARGUMENT`. The `ListingChanged` event of the update SHALL carry the stock as stored after the delta.

#### Scenario: A stale edit form does not restore sold stock
- **GIVEN** a listing created with stock 10 whose stock is 7 after a reservation of 3
- **WHEN** the owner calls `UpdateListing` with a new title, `Listing.stock` 10 and no `stock_delta`
- **THEN** the stored stock is 7, the title is new and the `ListingChanged` outbox row carries stock 7
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/stock_delta_pg_test.go` `TestUpdateTxDoesNotWriteStockFromTheRequest_Postgres`; `contexts/catalog/listing/internal/store/stock_delta_pg_test.go` `TestStockDeltaAndReserveRaceKeepsBoth_Postgres`

#### Scenario: A restock adds to the current stock
- **GIVEN** a listing whose stock is 7
- **WHEN** the owner calls `UpdateListing` with `stock_delta` 5
- **THEN** the response and the stored stock are 12 and the outbox row carries stock 12
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventAppliesStockDelta`

#### Scenario: A sale and a restock racing both survive
- **GIVEN** a listing with stock 10
- **WHEN** a reservation of 3 and an `UpdateListing` with `stock_delta` 5 run concurrently
- **THEN** the final stock is 12 in either order
- **VERIFIED BY**: `listing` `internal/store` `TestStockDeltaAndReserveRaceKeepsBoth_Postgres`

#### Scenario: A delta below zero is refused and nothing is written
- **GIVEN** a listing with stock 7 and title "A"
- **WHEN** the owner calls `UpdateListing` with title "B" and `stock_delta` -8
- **THEN** the call fails `FAILED_PRECONDITION`, the stock is 7, the title is still "A" and no outbox row is written
- **VERIFIED BY**: `listing` `internal/store` `TestStockDeltaBelowZeroRollsBackUpdate_Postgres`

#### Scenario: A delta cannot withdraw units held by a reservation
- **GIVEN** a listing created with stock 10 and an active reservation of 4 (stock 6)
- **WHEN** the owner sends `stock_delta` -7, and then `stock_delta` -6
- **THEN** the first call fails `FAILED_PRECONDITION` with stock 6, the second succeeds with stock 0, and releasing the reservation afterwards makes stock 4
- **VERIFIED BY**: `listing` `internal/store` `TestStockDeltaCannotTakeReservedUnits_Postgres`

#### Scenario: A delta of exactly minus the stock is accepted
- **GIVEN** a listing with stock 7
- **WHEN** the owner sends `stock_delta` -7
- **THEN** the stock is 0
- **VERIFIED BY**: `listing` `internal/store` `TestStockDeltaToExactlyZero_Postgres`

#### Scenario: A delta that overflows is invalid
- **GIVEN** a listing with stock 2147483647
- **WHEN** the owner sends `stock_delta` 1
- **THEN** the call fails `INVALID_ARGUMENT` and the stock is unchanged
- **VERIFIED BY**: `listing` `internal/store` `TestStockDeltaOverflowInvalidArgument_Postgres`

#### Scenario: A non-owner cannot change stock
- **WHEN** a seller who does not own the listing calls `UpdateListing` with `stock_delta` 5
- **THEN** the call fails `PERMISSION_DENIED` and the stock is unchanged; a caller without `listing.write` fails `PERMISSION_DENIED` and an anonymous caller `UNAUTHENTICATED`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingStockDeltaNonOwnerDenied`

#### Scenario: A held or banned listing refuses a stock delta
- **GIVEN** the owner's listing is `held`
- **WHEN** the owner sends `stock_delta` 5
- **THEN** the call fails `FAILED_PRECONDITION` and the stock is unchanged
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventHeldRefusesStockDelta`

#### Scenario: A seller's stock edit is reflected in search
- **GIVEN** a published listing whose search stock is 8
- **WHEN** the seller restocks through the gateway so that the stored stock becomes 50
- **THEN** within 30 seconds `SearchListings` returns that listing with `stock` 50
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/stock_delta_test.go` `TestUpdateWithEventAppliesStockDelta`; `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_ListingChangedCarriesStock`; `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_NewerListingChangedReplacesStock`

## REMOVED Requirements

### Requirement: UpdateListing writes stock only through an explicit signed delta
**Reason**: No admin edits the listing of another seller.
**Migration**: See "Stock is written only through an explicit signed delta".
