## ADDED Requirements

### Requirement: The live stock lookup checks the caller before the request

`GetListingStock` SHALL check the caller before it validates the request, so a refused caller learns nothing about what a valid request looks like.

#### Scenario: A refused caller learns nothing about the request

- **WHEN** an anonymous caller calls `GetListingStock` with no ids
- **THEN** the call fails with `unauthenticated`, not with `invalid_argument`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockChecksTheCallerFirst`
