# listing-stock-edits Specification

## Purpose
Defines how a listing and its variants are created and edited in `listing` without overwriting stock: stock moves only by an explicit signed delta, and variants keep their identity.

## Requirements

### Requirement: UpdateListing writes stock only through an explicit signed delta

`ListingService.UpdateListing` SHALL change the stock of the base listing only when `stock_delta` is non-zero, by adding it to the stored stock inside the update's transaction with one conditional statement (`stock = stock + delta` where the result is at least 0, computed in 64 bits). `Listing.stock` in the request SHALL be ignored for an existing listing, so an edit of title, price or any other field never writes stock. A delta that would leave stock below 0, which includes taking units held by active reservations because reserve already subtracts them from stock, SHALL fail the whole update with `FAILED_PRECONDITION` and write nothing (no row change, no outbox row). A result above 2147483647 SHALL fail `INVALID_ARGUMENT`. The same rules SHALL apply to an admin editing another seller's listing, and that admin update's audit event SHALL carry `stock_delta`. The `ListingChanged` event of the update SHALL carry the stock as stored after the delta.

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

#### Scenario: An admin stock edit is audited with the delta
- **WHEN** an admin calls `UpdateListing` with `stock_delta` -2 on another seller's listing
- **THEN** the audit event `listing.admin_update` is written first with metadata `stock_delta` `-2`, and when the audit store is down the call fails `UNAVAILABLE` and the stock is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestAdminUpdateListingAuditCarriesStockDelta`

#### Scenario: A seller's stock edit is reflected in search
- **GIVEN** a published listing whose search stock is 8
- **WHEN** the seller restocks through the gateway so that the stored stock becomes 50
- **THEN** within 30 seconds `SearchListings` returns that listing with `stock` 50
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/stock_delta_test.go` `TestUpdateWithEventAppliesStockDelta`; `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_ListingChangedCarriesStock`; `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_NewerListingChangedReplacesStock`

### Requirement: Variants keep their identity and stock across an update

`UpdateListing` SHALL upsert `listing.variants` by `id`: a variant with an id of this listing SHALL have name, sku, price and image updated and its stock left untouched; a variant without an id SHALL be inserted with a new id and the `stock` it carries as its initial stock (at least 0); a variant id that is not a variant of the listing SHALL fail `INVALID_ARGUMENT`. `variant_stock_deltas` SHALL apply to existing variants with the delta rules of the base stock, once per `variant_id` (a repeated id or an unknown id SHALL fail `INVALID_ARGUMENT`), in the same transaction as the rest of the update, so any refusal rolls back everything. A variant of the listing that is absent from the request SHALL be removed only when it has no active reservation, else the update SHALL fail `FAILED_PRECONDITION`; the variant rows to remove SHALL be locked before that check.

#### Scenario: An update keeps variant ids and their stock
- **GIVEN** a listing with variants V1 (stock 5) and V2 (stock 3), and a reservation of 2 on V1 (V1 stock 3)
- **WHEN** the owner updates the listing with V1 and V2 carrying their ids, stock 5 and 3, and a new title
- **THEN** V1 and V2 keep their ids, their stock stays 3 and 3, and releasing the reservation makes V1 stock 5
- **VERIFIED BY**: `listing` `internal/store` `TestUpdateKeepsVariantIdsAndStock_Postgres`

#### Scenario: A variant restock is a delta
- **GIVEN** variant V1 with stock 3
- **WHEN** the owner sends `variant_stock_deltas` of V1 +4
- **THEN** V1 stock is 7 and the base stock is unchanged
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventAppliesVariantStockDelta`

#### Scenario: A variant delta below zero rolls back the whole update
- **GIVEN** variant V1 with stock 3 and a listing titled "A"
- **WHEN** the owner sends title "B", `stock_delta` +10 and a V1 delta of -4
- **THEN** the call fails `FAILED_PRECONDITION` and the title, the base stock and V1 stock are all unchanged
- **VERIFIED BY**: `listing` `internal/store` `TestVariantDeltaBelowZeroRollsBackEverything_Postgres`

#### Scenario: A new variant takes its initial stock
- **WHEN** the owner updates the listing with one extra variant without an id and stock 6
- **THEN** the variant is stored with a new id and stock 6 and the existing variants are unchanged
- **VERIFIED BY**: `listing` `internal/store` `TestUpdateInsertsNewVariantWithInitialStock_Postgres`

#### Scenario: A foreign or duplicated variant id is invalid
- **WHEN** the owner sends a variant id of another listing in `listing.variants`, or an unknown id in `variant_stock_deltas`, or the same variant id twice in `variant_stock_deltas`
- **THEN** each call fails `INVALID_ARGUMENT` and nothing is written
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventRejectsUnknownOrDuplicateVariantIds`

#### Scenario: A variant with an active reservation cannot be removed
- **GIVEN** variant V1 has an active reservation
- **WHEN** the owner updates the listing without V1
- **THEN** the call fails `FAILED_PRECONDITION` and V1 still exists; the same update succeeds once the reservation is released and then V1 is gone
- **VERIFIED BY**: `listing` `internal/store` `TestVariantRemovalRefusedWithActiveReservation_Postgres`

#### Scenario: A removal racing a reserve cannot lose the reservation
- **WHEN** an update removing V2 and a reservation on V2 run concurrently
- **THEN** either the removal fails `FAILED_PRECONDITION` or the reserve fails, and no active reservation points at a missing variant
- **VERIFIED BY**: `listing` `internal/store` `TestVariantRemovalRacingReserve_Postgres`

### Requirement: CreateListing assigns the id and validates the fields

`CreateListing` SHALL ignore a client-supplied `listing.id` and store a new uuid. `CreateListing` and `UpdateListing` SHALL reject with `INVALID_ARGUMENT`, before any write: a title that is empty after trimming or longer than 200 characters; a price below 1 or above 1,000,000,000,000; a negative stock or variant stock (on create); a negative variant price (0 means "use the listing price" and SHALL stay valid). The same rules SHALL apply on the admin path.

#### Scenario: A client-chosen id is ignored
- **WHEN** a seller calls `CreateListing` twice with `listing.id` "mine" and two different titles
- **THEN** both succeed with two different server-generated uuid ids and no listing has the id "mine"
- **VERIFIED BY**: `listing` `internal/listing` `TestCreateWithEventIgnoresClientId`

#### Scenario: An empty or overlong title is refused
- **WHEN** a seller calls `CreateListing` with title "   ", and then with a 201-character title
- **THEN** both calls fail `INVALID_ARGUMENT` and no row is written; a 200-character title succeeds
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateListingTitleBounds`

#### Scenario: A price of zero or below is refused
- **WHEN** a seller calls `CreateListing` with price 0, with price -1, and with price 1000000000001
- **THEN** each call fails `INVALID_ARGUMENT`; price 1 and price 1000000000000 succeed
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateListingPriceBounds`

#### Scenario: Negative stock and negative variant price are refused, a zero variant price is kept
- **WHEN** a seller calls `CreateListing` with stock -1, and with a variant of price -1, and with a variant of price 0
- **THEN** the first two fail `INVALID_ARGUMENT`; the third succeeds and the variant keeps price 0
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateListingStockAndVariantPriceBounds`

#### Scenario: An update is validated like a create
- **WHEN** the owner calls `UpdateListing` with price 0, and then with an empty title
- **THEN** both fail `INVALID_ARGUMENT` and the stored listing is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingFieldBounds`

#### Scenario: A caller without the write scope is denied before validation
- **WHEN** a user without `listing.write` calls `CreateListing` with price 0
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateListingRequiresWriteScopeBeforeValidation`

### Requirement: A variant has the limits of its listing

`CreateListing` and `UpdateListing` SHALL reject with `INVALID_ARGUMENT`, before any write, a variant price above 1,000,000,000,000, the maximum of the listing price, for a new variant and for an existing one. The stock of a variant SHALL be at most 2147483647, the maximum of the base stock: a variant delta whose result is higher SHALL fail the whole update with `INVALID_ARGUMENT`. The same rules SHALL apply on the admin path.

#### Scenario: A variant price above the maximum is refused
- **WHEN** a seller creates a listing, or the owner or an admin updates one, with a variant of price 1000000000001, and then with price 1000000000000
- **THEN** the first call fails `INVALID_ARGUMENT` and writes nothing, and the second stores the price
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_limits_test.go` `TestCreateListingVariantPriceMaximum`, `contexts/catalog/listing/internal/rpc/variant_limits_test.go` `TestUpdateListingVariantPriceMaximum`, `contexts/catalog/listing/internal/listing/price_property_test.go` `TestProperty_ListingIsStoredExactlyWhenItsPricesAndStocksAreInRange`

#### Scenario: A variant stock stops at the maximum
- **WHEN** the owner sends a variant delta that would make the stock 2147483648, and then one that makes it 2147483647
- **THEN** the first call fails `INVALID_ARGUMENT` and changes nothing, and the second stores 2147483647
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/variant_stock_limit_test.go` `TestUpdateListingVariantStockMaximum`, `contexts/catalog/listing/internal/store/variant_stock_limit_pg_test.go` `TestVariantStockMaximum_Postgres`

### Requirement: Reserved units always fit when they come back

A positive stock change of a listing or of a variant SHALL be refused with `INVALID_ARGUMENT` when the new stock plus the units of its reservations that are not released, active or committed, would be above 2147483647. The check SHALL run after the update holds the row of the listing, so a reservation that commits first is counted. A release or a sweep SHALL therefore never fail because the stock is too high.

#### Scenario: A restock that leaves no room for reserved units is refused
- **GIVEN** a listing or a variant with stock 10 and a reservation of 4 (stock 6), active or committed
- **WHEN** the owner sends a delta of 2147483638, and then one of 2147483637
- **THEN** the first call fails `INVALID_ARGUMENT` and changes nothing, the second succeeds, and the release or the sweep of the reservation then makes the stock 2147483647
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/restock_reserved_pg_test.go` `TestARestockLeavesRoomForTheUnitsThatCanComeBack_Postgres`

#### Scenario: A restock that waits for a reserve counts its units
- **WHEN** a restock starts while a reservation of the same listing is not committed yet, and only the units of that reservation make it too high
- **THEN** the restock fails `INVALID_ARGUMENT` after the reservation commits, and the units can be released
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/restock_reserved_pg_test.go` `TestARestockDuringAReserveCountsTheReservedUnits_Postgres`
