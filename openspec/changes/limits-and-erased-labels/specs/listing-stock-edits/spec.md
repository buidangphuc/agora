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
