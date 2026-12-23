## ADDED Requirements

### Requirement: The indexer consumes events through the SDK consumer and parks malformed ones at once

The indexer SHALL consume `KAFKA_LISTING_TOPIC` (default `listing.events`) in group `KAFKA_CONSUMER_GROUP` (default `team-search-indexer`) with `consume.NewConsumer`. A handler error SHALL be retried with exponential backoff (100 ms doubling to 30 s) for at most 25 s from the first failure (go-sdk `RetryBudget`, no attempt limit), after which the record SHALL be published unchanged in key and value to `search-indexer.<topic>.dlq`. A record whose payload cannot be decoded, or a listing, stock, sales or rating event with an empty listing id, a negative count or stock, a rating outside 0 to 5, or no `changed_at` (sales, rating) or `occurred_at` (stock), SHALL be returned as `consume.Permanent` and published to the dead-letter topic at once without retries. The consumer SHALL poll one record at a time (`MaxPollRecords` 1). When the DLQ publish fails the indexer SHALL NOT commit the offset past the record and SHALL return an error. Offsets SHALL commit once per fetch, and a fetch holds one record.

#### Scenario: A malformed stock event is parked without retry
- **WHEN** the indexer consumes a `ListingStockChanged` with a negative `stock` keyed `listing-1`
- **THEN** the handler runs exactly once and `search-indexer.listing.events.dlq` receives one record with key `listing-1` and the original value
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestIndexerParksMalformedStockEvent`

#### Scenario: An undecodable record is parked without retry
- **WHEN** the indexer consumes a record whose value is not an `EventEnvelope`, and a `ListingStockChanged` with an empty `listing_id`
- **THEN** the handler runs exactly once for each and `search-indexer.listing.events.dlq` receives both records unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestIndexerParksUndecodableRecordWithoutRetry`

#### Scenario: A listing event updates the read-model
- **WHEN** the indexer consumes a valid `ListingChanged` for a published listing
- **THEN** the read-model fake holds the document with the event's version
- **VERIFIED BY**: `contexts/catalog/search/internal/events` `TestListingEventHandler_VectorizesPublishedListing`

#### Scenario: A failing DLQ publish does not advance the offset
- **GIVEN** a handler that always fails and a DLQ producer that always fails
- **WHEN** the indexer consumes one record and then a new consumer starts in the same group
- **THEN** the first run returns an error and the new consumer receives the same record again
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestIndexerDLQFailureDoesNotAdvanceOffset`

#### Scenario: A recoverable handler error does not park the record
- **WHEN** the handler fails twice for a record and then succeeds
- **THEN** `search-indexer.listing.events.dlq` receives no record and the offset is committed
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestIndexerRecoversBeforeDLQ`

## REMOVED Requirements

### Requirement: The indexer consumes listing events through the SDK consumer

**Reason**: It required a stock event with a negative `stock` or no `occurred_at` to be retried before it is parked.
**Migration**: Replaced by `The indexer consumes events through the SDK consumer and parks malformed ones at once`, which keeps every other rule and scenario.
