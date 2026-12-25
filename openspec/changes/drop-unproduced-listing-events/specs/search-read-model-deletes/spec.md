## MODIFIED Requirements

### Requirement: A deleted listing cannot be resurrected by an older event

When `search` applies a delete (`ListingChanged` with change type DELETED), it SHALL keep a tombstone for that listing that records
the delete event's `occurred_at`. A `ListingChanged` whose `occurred_at` is at or before the tombstone's, or that has no
`occurred_at`, SHALL be ignored while the tombstone exists. A `ListingChanged` newer than the tombstone (which only the
domain can produce, for example a re-approved listing) SHALL replace it.

#### Scenario: A stale listing update after delete does not bring it back

- **GIVEN** a seller's published listing that appears in search
- **WHEN** the seller deletes it through the gateway and a `ListingChanged` (UPDATED, status published) for it with an `occurred_at` before the delete is then published to `listing.events`
- **THEN** after the search indexer has consumed past that event, neither `SearchListings` for its title nor `Suggest` for its title prefix returns it
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tombstone_integration_test.go` `TestIT_Tombstone_StaleEqualOrUnversionedUpsertIsNoop`

#### Scenario: A redelivered create after delete does not bring it back

- **GIVEN** a listing that was created and then deleted through the gateway
- **WHEN** the original `ListingChanged` (CREATED) record for it is read from `listing.events` and published again unchanged
- **THEN** after the search indexer has consumed past the copy, `SearchListings` for its title does not return it
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tombstone_integration_test.go` `TestIT_Tombstone_StaleEqualOrUnversionedUpsertIsNoop`

#### Scenario: An event of an unknown type deletes nothing

- **GIVEN** a published listing in the read-model
- **WHEN** an event of a type that `listing` does not send, for example `platform.listing.v1.ListingStatusChanged`, names that listing
- **THEN** the event is acknowledged and the document does not change
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_tape_test.go` `TestListingEventTape`

## REMOVED Requirements

### Requirement: Partial and stock updates never revive a deleted listing

**Reason**: The partial update events are gone.

**Migration**: See "Stock updates never revive a deleted listing".

## ADDED Requirements

### Requirement: Stock updates never revive a deleted listing

While a tombstone exists, a `ListingStockChanged` for that listing SHALL leave it deleted, whatever its `occurred_at`.

#### Scenario: A stock event for a deleted listing is ignored

- **GIVEN** a listing deleted through the gateway
- **WHEN** a valid `ListingStockChanged` with stock 5 and an `occurred_at` after the delete is published to `listing.events`
- **THEN** after the search indexer has consumed past that event, `SearchListings` for its title with `filters["in_stock"]="true"` does not return it and the record is not on `listing.events.dlq`
- **VERIFIED BY**: `contexts/catalog/search/internal/index/stock_integration_test.go` `TestIT_Stock_EventOnTombstoneIsNoop`
