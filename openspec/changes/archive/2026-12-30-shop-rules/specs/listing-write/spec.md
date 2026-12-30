## MODIFIED Requirements

### Requirement: A seller changes price and stock of many listings in one call

`BatchUpdateOffers` SHALL accept 1 to 50 updates, each naming a listing of the caller and optionally one of its variants, with a new price
and the price the seller saw, or a stock delta and the stock the seller saw, or both. It SHALL need the scope `listing.write` and SHALL
answer one result per update in the order of the request: `OK`, `CONFLICT`, `STOCK_BELOW_ZERO`, `LOCKED`, `NOT_FOUND`, `INVALID` or
`NOT_APPLIED`, with the stored price and stock. The updates of one listing SHALL be applied together or not at all, with one
`ListingChanged`; different listings SHALL NOT affect each other. A price change SHALL NOT change the status of the listing. `LOCKED` SHALL be answered for a `banned` listing and for a `held` listing whose reason is not `shop_not_active`; a listing held only for its shop SHALL be changed like any other.

#### Scenario: Bulk offers: price and stock change and the rest stays
- **WHEN** the owner sends a new price and a stock delta for a listing and one of its variants
- **THEN** both rows have the new price and stock, title, status and the other variants are unchanged, and one `ListingChanged` with the new values is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersChangesPriceAndStockOnly_Postgres`

#### Scenario: Bulk offers: a stale price is a conflict and writes nothing
- **WHEN** the expected price of a variant is not the stored one, and the same call has a valid stock delta for the listing
- **THEN** the variant answers `CONFLICT` with the stored price, the listing row answers `NOT_APPLIED`, and no price, stock or event is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersRefusals_Postgres`

#### Scenario: Bulk offers: a refused listing does not stop the others
- **WHEN** a call has updates for a valid listing, a banned one, one of another seller and one whose delta goes below zero
- **THEN** the results are `OK`, `LOCKED`, `NOT_FOUND` and `STOCK_BELOW_ZERO`, and only the first listing changed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersRefusals_Postgres`, `contexts/catalog/listing/internal/rpc/offer_update_test.go` `TestBatchUpdateOffersAnswersInTheOrderOfTheRequest`

#### Scenario: Bulk offers: a sale and a restock at the same time both count
- **WHEN** units are reserved while the owner restocks the same listing with an expected stock that is already old
- **THEN** the stored stock has both changes and the result is `OK` with that stock
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersAndReservationsAtTheSameTime_Postgres`

#### Scenario: Bulk offers: a repeated save adds the stock once
- **WHEN** the same call with the same idempotency key is sent twice, one after the other or at the same time
- **THEN** the stock changed once, one event exists, and both answers are equal
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersRepeatedKeyAppliesOnce_Postgres`

#### Scenario: Bulk offers: a used key with other changes is refused
- **WHEN** a key that was used for a listing is sent again with another delta for it
- **THEN** the result is `INVALID` and nothing changes
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestUpdateOffersRepeatedKeyAppliesOnce_Postgres`

#### Scenario: Bulk offers: a malformed call is refused as a whole
- **WHEN** a call has no update, 51 updates, the same listing and variant twice, an update without a listing id, or no key
- **THEN** it fails with `INVALID_ARGUMENT` and nothing is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/offer_update_test.go` `TestBatchUpdateOffersRefusesAMalformedCall`

#### Scenario: Bulk offers: a price outside the limits or an empty change is invalid
- **WHEN** an update has a listing price of 0, a price above 1000000000000, or neither a price nor a stock change
- **THEN** its result is `INVALID` and the other listings of the call are applied
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/offer_update_test.go` `TestBatchUpdateOffersMarksInvalidUpdates`

#### Scenario: Bulk offers: the caller needs the write scope
- **WHEN** a user without `listing.write` calls `BatchUpdateOffers`
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/offer_update_test.go` `TestBatchUpdateOffersNeedsTheWriteScope`

#### Scenario: Bulk offers: stored results are deleted after a day
- **WHEN** the sweeper runs and a stored result is 25 hours old and another 23 hours
- **THEN** only the older one is deleted
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/offer_update_pg_test.go` `TestPurgeOfferResults_Postgres`, `contexts/catalog/listing/internal/listing/offer_update_test.go` `TestSweepOncePurgesOfferResultsAfterADay`

#### Scenario: Bulk offers: the gateway sends the call once
- **WHEN** a signed-in seller calls `BatchUpdateOffers` and `listing` answers `UNAVAILABLE`
- **THEN** the gateway sent it once and passes the error on
- **VERIFIED BY**: `edge/gateway/internal/edge/listing_offers_test.go` `TestBatchUpdateOffersIsSentOnce`
