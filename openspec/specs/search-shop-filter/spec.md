# search-shop-filter Specification

## Purpose
The shop in the search document, the filter by shop, and the command that fills the field for present listings.

## Requirements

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

#### Scenario: Search shop: The filter opens no draft
- **WHEN** a seller asks for drafts and names the shop of another seller
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/shop_filter_test.go` `TestTheShopFilterIsAllowedAndOpensNoDrafts`

#### Scenario: Search shop: A resent listing changes nothing else
- **WHEN** a follower of the seller and a subscriber of the product get a `ListingChanged` with unchanged values
- **THEN** the follow feed keeps its order and no second notice is sent
- **VERIFIED BY**: `contexts/community/engagement/internal/store/feed_order_test.go` `TestAResentListingDoesNotMoveUpTheFeed`
