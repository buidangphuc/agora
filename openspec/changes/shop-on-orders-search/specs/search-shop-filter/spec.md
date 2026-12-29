## ADDED Requirements

### Requirement: A search can be narrowed to one shop

`search` SHALL index the `shop_id` of a `ListingChanged` and SHALL return only the published listings of that shop when a search names it, and not those of another shop.

#### Scenario: Search shop: Filter by shop
- **WHEN** two shops have published products with the same words and a search names one shop
- **THEN** only the products of that shop are returned, and those of the other shop are never returned
- **VERIFIED BY**: `contexts/catalog/search/internal/index/shop_filter_test.go` `TestSearchFiltersByShop`

#### Scenario: Search shop: Every listing is sent again
- **WHEN** the command of `listing` runs twice
- **THEN** each run sends one `ListingChanged` with its shop for every listing, and no listing changes
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/resend_listings_pg_test.go` `TestResendSendsEveryListing`
