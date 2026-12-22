## ADDED Requirements

### Requirement: A search page is bounded to the result window

`SearchListings` and `ListSavedSearches` SHALL decode the page cursor and page size with `from` the decimal cursor offset and `size` the clamped page size (at most 50), and SHALL fail `InvalidArgument` with the message `page out of range` when `from + size` exceeds 10,000, before any call to OpenSearch. A cursor that is not a non-negative decimal SHALL keep meaning offset 0 as today. The `Internal` code SHALL NOT be returned for a deep page.

#### Scenario: A page inside the window is served
- **WHEN** a client searches with cursor `9950` and page size 50
- **THEN** the call succeeds
- **VERIFIED BY**: team-search `internal/rpc` `TestSearchPageAtWindowEdgeIsServed`

#### Scenario: A page beyond the window is invalid
- **WHEN** a client searches with cursor `9951` and page size 50, and another with cursor `1000000`
- **THEN** both fail `InvalidArgument` with `page out of range` and no OpenSearch request is made
- **VERIFIED BY**: team-search `internal/rpc` `TestSearchPageBeyondWindowInvalidArgument`

#### Scenario: A saved-search listing is bounded the same way
- **WHEN** a user calls `ListSavedSearches` with cursor `20000`
- **THEN** the call fails `InvalidArgument`
- **VERIFIED BY**: team-search `internal/rpc` `TestListSavedSearchesBeyondWindowInvalidArgument`

#### Scenario: A malformed cursor still means offset zero
- **WHEN** a client searches with cursor `abc` or `-5`
- **THEN** the call succeeds and returns the first page
- **VERIFIED BY**: team-search `internal/rpc` `TestSearchMalformedCursorIsOffsetZero`

#### Scenario: Deep paging inside the window in hybrid mode reports lexical
- **WHEN** a client requests hybrid mode with an offset of `HYBRID_FUSION_WINDOW` (200) and page size 10
- **THEN** the call succeeds and `model_version` equals `lexical@v1`
- **VERIFIED BY**: team-search `internal/rpc` `TestHybridDeepPagingStillReportsLexical`

## MODIFIED Requirements

### Requirement: The indexer consumes listing events through the SDK consumer

The indexer SHALL consume `KAFKA_LISTING_TOPIC` (default `listing.events`) in group `KAFKA_CONSUMER_GROUP` (default `team-search-indexer`) with `consume.NewConsumer`. A handler error SHALL be retried with exponential backoff (100 ms doubling to 30 s) for at most 25 s from the first failure (go-sdk `RetryBudget`, no attempt limit), after which the record SHALL be published unchanged in key and value to `<topic>.dlq`. A record whose payload cannot be decoded, or a listing, stock, sales or rating event with an empty listing id, SHALL be returned as `consume.Permanent` and published to the dead-letter topic at once without retries. The consumer SHALL poll one record at a time (`MaxPollRecords` 1). When the DLQ publish fails the indexer SHALL NOT commit the offset past the record and SHALL return an error. Offsets SHALL commit once per fetch, and a fetch holds one record. A `ListingStockChanged` with a negative `stock` or no `occurred_at` SHALL be retried and parked, never acknowledged silently.

#### Scenario: A malformed stock event is retried and parked
- **WHEN** the indexer consumes a `ListingStockChanged` with a negative `stock` keyed `listing-1`
- **THEN** the handler runs at least twice before the retry budget ends and `listing.events.dlq` receives one record with key `listing-1` and the original value
- **VERIFIED BY**: `team-search/internal/app` `TestIndexerParksMalformedStockEvent`

#### Scenario: An undecodable record is parked without retry
- **WHEN** the indexer consumes a record whose value is not an `EventEnvelope`, and a `ListingStockChanged` with an empty `listing_id`
- **THEN** the handler runs exactly once for each and `listing.events.dlq` receives both records unchanged
- **VERIFIED BY**: `team-search/internal/app` `TestIndexerParksUndecodableRecordWithoutRetry`

#### Scenario: A listing event updates the read-model
- **WHEN** the indexer consumes a valid `ListingChanged` for a published listing
- **THEN** the read-model fake holds the document with the event's version
- **VERIFIED BY**: `team-search/internal/events` `TestListingEventHandler_VectorizesPublishedListing`

#### Scenario: A failing DLQ publish does not advance the offset
- **GIVEN** a handler that always fails and a DLQ producer that always fails
- **WHEN** the indexer consumes one record and then a new consumer starts in the same group
- **THEN** the first run returns an error and the new consumer receives the same record again
- **VERIFIED BY**: `team-search/internal/app` `TestIndexerDLQFailureDoesNotAdvanceOffset`

#### Scenario: A recoverable handler error does not park the record
- **WHEN** the handler fails twice for a record and then succeeds
- **THEN** `listing.events.dlq` receives no record and the offset is committed
- **VERIFIED BY**: `team-search/internal/app` `TestIndexerRecoversBeforeDLQ`
