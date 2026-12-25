## ADDED Requirements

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
