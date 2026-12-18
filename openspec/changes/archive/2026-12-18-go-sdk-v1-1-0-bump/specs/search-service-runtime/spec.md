## MODIFIED Requirements

### Requirement: The indexer consumes listing events through the SDK consumer

The indexer SHALL consume `KAFKA_LISTING_TOPIC` (default `listing.events`) in group `KAFKA_CONSUMER_GROUP` (default `team-search-indexer`) with `consume.NewConsumer`. A handler error SHALL be retried with exponential backoff (100 ms doubling to 30 s) for at most 25 s from the first failure (go-sdk `RetryBudget`, no attempt limit), after which the record SHALL be published unchanged in key and value to `<topic>.dlq`. The consumer SHALL poll one record at a time (`MaxPollRecords` 1). When the DLQ publish fails the indexer SHALL NOT commit the offset past the record and SHALL return an error. Offsets SHALL commit once per fetch, and a fetch holds one record. A `ListingStockChanged` with an empty `listing_id`, a negative `stock` or no `occurred_at` SHALL be retried and parked, never acknowledged silently.

#### Scenario: A malformed stock event is retried and parked

- **WHEN** the indexer consumes a `ListingStockChanged` with a negative `stock` keyed `listing-1`
- **THEN** the handler runs at least twice before the retry budget ends and `listing.events.dlq` receives one record with key `listing-1` and the original value
- **VERIFIED BY**: `team-search/internal/app` `TestIndexerParksMalformedStockEvent`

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
