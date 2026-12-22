## MODIFIED Requirements

### Requirement: Stock never regresses under out-of-order or redelivered events

The read-model SHALL order stock writes by the envelope's `occurred_at`, independently of the order in which other
listing fields are written: a `ListingStockChanged` or `ListingChanged` whose `occurred_at` is not newer than the
stock already stored SHALL leave the stored stock unchanged. A `ListingStockChanged` SHALL NOT create a document for a
listing the read-model does not hold. A `ListingStockChanged` with an empty `listing_id` SHALL NOT be applied and SHALL be
parked on the dead-letter topic (`listing.events.dlq`) at once without retries; one with a negative `stock` or no
`occurred_at` SHALL NOT be applied and SHALL be retried and then parked on the same topic, never acknowledged silently.

#### Scenario: A stale stock event does not roll stock back

- **GIVEN** a listing whose search stock is 8 after a real checkout
- **WHEN** a `ListingStockChanged` with stock 10 and an `occurred_at` earlier than that checkout's event is published to `listing.events`
- **THEN** after the search indexer has consumed past that event, `SearchListings` still returns that listing with `stock` 8
- **VERIFIED BY**: `team-search/internal/index/stock_integration_test.go` `TestIT_Stock_InOrderAndReversedEndAtNewest`

#### Scenario: A stock event for an unknown listing creates nothing

- **WHEN** a valid `ListingStockChanged` with stock 5 for a listing id that was never created is published to `listing.events`
- **THEN** after the search indexer has consumed past that event, the read-model holds no document for that id and no search returns it
- **VERIFIED BY**: `team-search/internal/index/stock_integration_test.go` `TestIT_Stock_EventForMissingDocCreatesNothing`

#### Scenario: A malformed stock event is parked, not applied

- **GIVEN** a listing whose search stock is 10
- **WHEN** a `ListingStockChanged` for that listing with stock -1 is published to `listing.events`
- **THEN** within 60 seconds that record appears on `listing.events.dlq` and `SearchListings` still returns the listing with `stock` 10
- **VERIFIED BY**: `team-search/internal/app/indexer_test.go` `TestIndexerParksMalformedStockEvent`

#### Scenario: A stock event with no listing id is parked at once

- **WHEN** a `ListingStockChanged` with an empty `listing_id` is published to `listing.events`
- **THEN** within 10 seconds that record appears on `listing.events.dlq` and no document changes
- **VERIFIED BY**: team-search `internal/events` `TestListingEventHandler_MalformedStockEventReturnsError` (empty listing_id is permanent); team-search `internal/app` `TestIndexerParksUndecodableRecordWithoutRetry` (a permanent error is parked on the DLQ without retry)
