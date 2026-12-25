# search-stock-read-model Specification

## Purpose
Defines how the search read-model learns each listing's stock from `listing.events`, keeps it correct when events
arrive late, twice or out of order, returns it on search hits and lets a buyer restrict a search to listings in stock.

## Requirements

### Requirement: Stock changes reach search results

`search` SHALL apply every `ListingStockChanged` envelope on `listing.events` to the listing's document in its
read-model, and SHALL take `Listing.stock` from every `ListingChanged` it applies. `SearchListings` (in every search
mode) and `RunSavedSearch` SHALL return the listing's current read-model stock on each `SearchHit.stock`. When the
read-model holds no stock for a listing (a document indexed before stock was projected and not yet replayed),
`SearchHit.stock` SHALL be absent; a stock of zero SHALL be present as `0`. A change SHALL be visible through the
gateway within 30 seconds of the event being written to `listing.events`.

#### Scenario: A checkout lowers the stock shown in search

- **GIVEN** a published listing with stock 10 that appears in search
- **WHEN** a buyer checks out quantity 2 of it through the gateway
- **THEN** within 30 seconds `SearchListings` through the gateway returns that listing with `stock` 8

#### Scenario: Cancelling the order restores the stock shown in search

- **GIVEN** that order has lowered the listing's search stock to 8
- **WHEN** the buyer cancels the order through the gateway
- **THEN** within 30 seconds `SearchListings` returns that listing with `stock` 10

#### Scenario: A saved search run shows the current stock

- **GIVEN** a buyer has saved a search whose query matches a listing with stock 10
- **WHEN** another buyer checks out quantity 3 of that listing and the first buyer then runs the saved search through the gateway
- **THEN** within 30 seconds `RunSavedSearch` returns that listing with `stock` 7
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/stock_hits_test.go` `TestSearchHitStock_PresentZeroAbsent`

### Requirement: Stock never regresses under out-of-order or redelivered events

The read-model SHALL order stock writes by the envelope's `occurred_at`, independently of the order in which other
listing fields are written: a `ListingStockChanged` or `ListingChanged` whose `occurred_at` is not newer than the
stock already stored SHALL leave the stored stock unchanged. A `ListingStockChanged` SHALL NOT create a document for a
listing the read-model does not hold. A `ListingStockChanged` with an empty `listing_id`, a negative `stock` or no `occurred_at` SHALL
NOT be applied and SHALL be parked on the dead-letter topic (`search-indexer.listing.events.dlq`) at once without retries,
never acknowledged silently.

#### Scenario: A stale stock event does not roll stock back

- **GIVEN** a listing whose search stock is 8 after a real checkout
- **WHEN** a `ListingStockChanged` with stock 10 and an `occurred_at` earlier than that checkout's event is published to `listing.events`
- **THEN** after the search indexer has consumed past that event, `SearchListings` still returns that listing with `stock` 8
- **VERIFIED BY**: `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_InOrderAndReversedEndAtNewest`

#### Scenario: A stock event for an unknown listing creates nothing

- **WHEN** a valid `ListingStockChanged` with stock 5 for a listing id that was never created is published to `listing.events`
- **THEN** after the search indexer has consumed past that event, the read-model holds no document for that id and no search returns it
- **VERIFIED BY**: `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_EventForMissingDocCreatesNothing`

#### Scenario: A malformed stock event is parked, not applied

- **GIVEN** a listing whose search stock is 10
- **WHEN** a `ListingStockChanged` for that listing with stock -1 is published to `listing.events`
- **THEN** within 60 seconds that record appears on `search-indexer.listing.events.dlq` and `SearchListings` still returns the listing with `stock` 10
- **VERIFIED BY**: `contexts/catalog/search/internal/app/indexer_test.go` `TestIndexerParksMalformedStockEvent`

#### Scenario: A stock event with no listing id is parked at once

- **WHEN** a `ListingStockChanged` with an empty `listing_id` is published to `listing.events`
- **THEN** within 10 seconds that record appears on `search-indexer.listing.events.dlq` and no document changes
- **VERIFIED BY**: `search` `internal/events` `TestListingEventHandler_MalformedStockEventReturnsError` (empty listing_id is permanent); `search` `internal/app` `TestIndexerParksUndecodableRecordWithoutRetry` (a permanent error is parked on the DLQ without retry)

### Requirement: A listing update keeps newer stock

When a `ListingChanged` is applied, its `Listing.stock` SHALL replace the stored stock only if the event is newer than
the stored stock; otherwise the stored stock SHALL be carried forward while the event's other fields are applied
under the document's own version guard.

#### Scenario: A late listing update does not overwrite newer stock

- **GIVEN** a listing created with stock 10 whose search stock is 8 after a real checkout
- **WHEN** a `ListingChanged` (UPDATED) for that listing with a new title, stock 10 and an `occurred_at` between its creation and that checkout is published to `listing.events`
- **THEN** within 30 seconds a search for the new title returns that listing with `stock` 8
- **VERIFIED BY**: `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_OlderListingChangedKeepsNewerStockButAppliesTitle`, `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_ListingChangedCarriesStock`

#### Scenario: A seller's stock edit is reflected in search

- **GIVEN** a seller's published listing with search stock 8
- **WHEN** the seller updates the listing's stock to 50 through the gateway
- **THEN** within 30 seconds `SearchListings` returns that listing with `stock` 50
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/stock_delta_test.go` `TestUpdateWithEventAppliesStockDelta`; `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_ListingChangedCarriesStock`; `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_NewerListingChangedReplacesStock`

### Requirement: Buyers can restrict a search to listings in stock

`filters["in_stock"] = "true"` on `SearchListings`, and in a saved search's `filters_json`, SHALL restrict the hits,
the total and every facet count to listings whose read-model stock is greater than zero, in every search mode
(lexical, semantic, hybrid and any fallback between them) and on `RunSavedSearch`. A listing with no read-model stock
SHALL NOT match. Without the filter, stock SHALL NOT affect which listings match. Any other value of
`filters["in_stock"]` SHALL be rejected with `INVALID_ARGUMENT` by `SearchListings`, `SaveSearch` and
`RunSavedSearch`.

#### Scenario: An in-stock search hides a sold-out listing

- **GIVEN** a published listing with stock 1 that matches a query
- **WHEN** a buyer checks out quantity 1 of it through the gateway
- **THEN** within 30 seconds `SearchListings` for that query with `filters["in_stock"]="true"` does not return it and its total no longer counts it, while the same search without the filter returns it with `stock` 0

#### Scenario: The in-stock filter applies in semantic and hybrid search

- **GIVEN** a sold-out listing and an in-stock listing that both match a query
- **WHEN** a buyer runs that query with `filters["in_stock"]="true"` in `SEARCH_MODE_SEMANTIC`, then in `SEARCH_MODE_HYBRID`
- **THEN** both responses return the in-stock listing and neither returns the sold-out one
- **VERIFIED BY**: `contexts/catalog/search/internal/index/hybrid_filters_integration_test.go` `TestIT_Knn_FiltersConstrainNeighboursAndScoreScale`, `contexts/catalog/search/internal/retrieval/hybrid_filters_test.go` `TestEngine_FiltersReachBothLegs`

#### Scenario: A saved in-stock search excludes sold-out listings

- **GIVEN** a buyer has saved a search with `filters_json` `{"in_stock":"true"}` and a query matching one sold-out and one in-stock listing
- **WHEN** the buyer runs the saved search through the gateway
- **THEN** the response returns the in-stock listing with its `stock` and not the sold-out one
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/in_stock_test.go` `TestInStockFilter_Validation`

#### Scenario: An invalid in_stock value is rejected

- **WHEN** a buyer calls `SearchListings` with `filters["in_stock"]="maybe"`, then `SaveSearch` with `filters_json` `{"in_stock":"yes"}`
- **THEN** both calls fail with `invalid_argument` and no saved search is created
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/in_stock_test.go` `TestInStockFilter_Validation`

### Requirement: Services can read live stock by listing id

`SearchService.GetListingStock` SHALL accept 1 to 10 non-empty listing ids and SHALL return one `ListingStock` per
requested id, in request order (a repeated id yields a repeated entry). Each entry's `stock` SHALL be the listing's
current projected base stock (net of reservations, no variant rollup), the same value `SearchHit.stock` returns, and SHALL be absent when the read-model holds no
document for the id, holds a tombstone, or holds no projected stock; a stock of zero SHALL be present as `0`. A request
with no ids, more than 10 ids or any empty id SHALL fail with `INVALID_ARGUMENT` before the index is read. The caller
SHALL be a principal of type `service` (go-sdk `auth.PrincipalType`, carried in `x-principal-type`) holding scope
`search:read`; scope alone is not enough because the gateway grants `search:read` to anonymous callers (anonymous callers
get `UNAUTHENTICATED`, user principals `PERMISSION_DENIED`). The RPC SHALL NOT be routed by `gateway`. The index read
SHALL have a server-side deadline of 200 ms; when the index cannot be read or the deadline passes the call SHALL fail
with `UNAVAILABLE` and SHALL NOT return partial entries. The call SHALL NOT log listing ids, only their count. A 10-id
call SHALL complete within 20 ms at p95 on the reference stack (`agora` with the OpenSearch overlay).

#### Scenario: Stock is returned in request order

- **GIVEN** published listings A with stock 5, B with stock 0 and C with stock 12 in the read-model
- **WHEN** a service calls `GetListingStock` with `[C, A, B]`
- **THEN** the response has exactly three entries `[C: 12, A: 5, B: 0]`, with B's `stock` present as `0`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockRequestOrder`

#### Scenario: A checkout is visible in the lookup

- **GIVEN** a published listing with stock 1 that appears in search
- **WHEN** a buyer checks out quantity 1 of it through the gateway
- **THEN** within 30 seconds `GetListingStock` for that listing returns `stock` 0

#### Scenario: An unknown listing has no stock

- **GIVEN** listing A with stock 5 and an id U that was never indexed
- **WHEN** a service calls `GetListingStock` with `[A, U]`
- **THEN** the response has two entries, A with `stock` 5 and U with `stock` absent
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockUnknownListing`

#### Scenario: A repeated id yields a repeated entry

- **GIVEN** listing A with stock 5
- **WHEN** a service calls `GetListingStock` with `[A, A]`
- **THEN** the response has two entries, both for A with `stock` 5
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockRepeatedID`

#### Scenario: A deleted listing has no stock

- **GIVEN** a listing that was indexed with stock 5 and then deleted (tombstone in the read-model)
- **WHEN** a service calls `GetListingStock` with its id
- **THEN** the response has one entry for it with `stock` absent
- **VERIFIED BY**: `contexts/catalog/search/internal/index/listing_stock_integration_test.go` `TestOpenSearchGetListingStockBatch`

#### Scenario: A document without projected stock has no stock

- **GIVEN** a document indexed before stock was projected and not replayed
- **WHEN** a service calls `GetListingStock` with its id
- **THEN** the entry's `stock` is absent, not `0`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockNoProjectedStock`, `contexts/catalog/search/internal/index/listing_stock_integration_test.go` `TestOpenSearchGetListingStockBatch`

#### Scenario: Ten ids is accepted, eleven is rejected

- **WHEN** a service calls `GetListingStock` with exactly 10 ids, then with 11 ids
- **THEN** the first call returns 10 entries and the second fails with `invalid_argument` without reading the index
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockIDLimit`

#### Scenario: An empty or malformed request is rejected

- **WHEN** a service calls `GetListingStock` with no ids, then with `["A", ""]`
- **THEN** both calls fail with `invalid_argument`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockInvalidRequest`

#### Scenario: A user or anonymous caller is refused

- **WHEN** an anonymous caller, then a user principal with `search:read`, then a service principal without `search:read`, calls `GetListingStock` with one valid id
- **THEN** the first fails with `unauthenticated`, the second and third with `permission_denied`, and no response carries stock
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockPrincipals`

#### Scenario: The gateway does not expose the lookup

- **WHEN** a client sends an HTTP request to the gateway for any path derived from `SearchService/GetListingStock`
- **THEN** the gateway answers HTTP `404` or `501` (unimplemented) (observed at the gateway's HTTP response), and `search` records no `GetListingStock` call
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`; `edge/gateway/internal/edge/unrouted_stock_test.go` `TestGetListingStockIsNotRoutedAtTheEdge`

#### Scenario: An unreachable index fails the call

- **GIVEN** the search index is unreachable
- **WHEN** a service calls `GetListingStock` with one valid id
- **THEN** the call fails with `unavailable` and returns no entries
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockIndexUnavailable`

#### Scenario: A slow index fails the call within the deadline

- **GIVEN** the search index answers slower than 200 ms
- **WHEN** a service calls `GetListingStock` with one valid id
- **THEN** the call fails with `unavailable` within 400 ms and returns no entries
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockDeadline`

#### Scenario: Requested ids are not logged

- **WHEN** a service calls `GetListingStock` with ids `[A, B]`
- **THEN** the captured `search` log lines for that call contain the id count 2 and neither id value
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockLogsCountOnly`

#### Scenario: A 10-id lookup is fast

- **GIVEN** the `agora` stack with the OpenSearch overlay and 10 indexed listings
- **WHEN** a service makes 200 sequential `GetListingStock` calls with those 10 ids
- **THEN** the p95 latency is at most 20 ms

### Requirement: Every variant keeps its newest stock

The read-model SHALL order the stock of each variant by the `occurred_at` of the events that carry that variant,
independently of the base stock, of the other variants and of the order of delivery. A `ListingStockChanged` or
`ListingChanged` that is not newer than the stored stock of a variant SHALL NOT change that stock or whether the variant
is in stock. A variant that the document does not hold SHALL NOT be created by a stock event.

#### Scenario: A late stock event of one variant is not lost behind another variant
- **GIVEN** a listing with variants V1 and V2 of stock 5 in the read-model
- **WHEN** a stock event of V2 with stock 3 is applied, and then an older stock event of V1 with stock 0
- **THEN** V1 has stock 0 and is not in stock, V2 has stock 3, and the base stock is that of the newer event
- **VERIFIED BY**: `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Stock_LateEventNeverLosesOrRollsBackAVariantStock`, `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Property_ReorderedEventsEndAtTheNewestStockOfEveryVariant`

#### Scenario: A late listing update does not roll back the stock of a variant
- **GIVEN** a listing whose variant V1 has stock 0 after a stock event
- **WHEN** an older ListingChanged with a new title and stock 5 for V1 is applied
- **THEN** the listing has the new title, and V1 still has stock 0 and is not in stock
- **VERIFIED BY**: `contexts/catalog/search/internal/index/event_order_property_integration_test.go` `TestIT_Stock_LateEventNeverLosesOrRollsBackAVariantStock`

### Requirement: The live stock lookup checks the caller before the request

`GetListingStock` SHALL check the caller before it validates the request, so a refused caller learns nothing about what a valid request looks like.

#### Scenario: A refused caller learns nothing about the request

- **WHEN** an anonymous caller calls `GetListingStock` with no ids
- **THEN** the call fails with `unauthenticated`, not with `invalid_argument`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/listing_stock_test.go` `TestGetListingStockChecksTheCallerFirst`
