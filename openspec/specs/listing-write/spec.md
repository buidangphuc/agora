# listing-write Specification

## Purpose
Defines how listing writes publish their events reliably: each write records its event in the same transaction (outbox), and a relayer publishes pending events at least once, with failure handling.

## Requirements

### Requirement: Listing writes record their event in the same transaction

`listing` SHALL persist the outgoing domain event to an `outbox_events` row **inside the same
database transaction** as the listing write (create, update, delete, and stock changes), so the
business row and the event row commit or roll back atomically. The request path SHALL NOT publish to
Kafka directly; there SHALL be no window in which the listing is committed but its event is not
recorded.

#### Scenario: Event row commits atomically with the listing

- **WHEN** a seller creates or updates a listing and the transaction commits
- **THEN** exactly one `outbox_events` row for that change exists with `status = 'pending'`, written
  under the same transaction as the `listings` row

#### Scenario: A rolled-back write leaves no event

- **WHEN** the listing write transaction fails and rolls back
- **THEN** no `outbox_events` row is left behind for that change and no event is ever produced

### Requirement: A relayer publishes pending events at least once

`listing` SHALL run a background relayer that periodically claims pending `outbox_events` rows,
produces each as a `platform.events.v1.EventEnvelope` to the `listing.events` topic keyed by
`listing_id`, and marks the row published on success. Delivery SHALL be **at-least-once**: a row is
marked published only after a successful produce, and a failure leaves the row to be retried. The
produced `EventEnvelope` SHALL be byte-compatible with the current format (same fields, same
`event_id` as stored on the row) so existing consumers are unaffected.

#### Scenario: Pending events are delivered exactly as before on the wire

- **WHEN** the relayer runs with `outbox_events` rows in `status = 'pending'`
- **THEN** each row is produced to `listing.events` with `key = listing_id` and an `EventEnvelope`
  identical in shape to the pre-change format, and the row moves to `status = 'published'`

#### Scenario: Event survives a Kafka publish failure and is delivered once the relayer retries

- **WHEN** a listing write commits while the Kafka produce is failing (broker unavailable)
- **THEN** the event is retained as a `pending` `outbox_events` row (not lost), and once Kafka is
  reachable the relayer produces it and marks it `published` — the event is delivered at least once

#### Scenario: A relayed event carries a stable id for consumer dedupe

- **WHEN** the relayer re-delivers a row after a crash between produce and mark-published
- **THEN** the re-delivered `EventEnvelope` carries the **same** `event_id` as the first delivery, so
  an idempotent consumer deduplicates it

### Requirement: The outbox relayer retries transient failures and parks permanent ones

The relayer of `listing` SHALL always run (no enable variable) and SHALL publish `outbox_events` rows through the SDK relayer keyed by `aggregate_id` (the listing id) on `KAFKA_LISTING_TOPIC`. A transient publish error SHALL leave the row pending and SHALL retry it with capped exponential backoff and no attempt limit. A permanent record error (`outbox.Permanent`, a broker record-size error) SHALL park the row in `status = 'failed'` with its last error. Rows SHALL be published in `seq` order per listing id: a parked or backing-off row SHALL hold back the later rows of the same listing id only; other listing ids SHALL NOT be held back.

#### Scenario: Transient Kafka failure keeps the row and retries it
- **WHEN** a listing write commits while the publisher returns a transient error for 3 passes and then succeeds
- **THEN** the row stays `pending` with `attempts` 3 during the failures and is `published` on the fourth pass, and exactly one record with that `event_id` is produced
- **VERIFIED BY**: `listing` `internal/store` `TestRelayerRetriesTransientFailureWithoutLimit`

#### Scenario: A poison row is parked without blocking other listings
- **WHEN** one listing's row fails with a permanent error while rows of two other listing ids are pending
- **THEN** that row is `failed` with its error recorded and both other rows are `published` in the same pass
- **VERIFIED BY**: `listing` `internal/store` `TestPoisonRowParkedOthersPublished`

#### Scenario: A parked row holds back only its own listing
- **WHEN** a listing id has a `failed` row followed by a newer `pending` row of the same listing id
- **THEN** the newer row is not published until the failed row is requeued, and then both are published in `seq` order
- **VERIFIED BY**: `listing` `internal/store` `TestParkedRowHoldsBackSameListingOnly`

#### Scenario: Pending rows are delivered with the same wire bytes
- **WHEN** the relayer publishes a `ListingChanged` row
- **THEN** the record key is the listing id, the value equals the stored `payload` bytes and the `EventEnvelope.event_id` equals the row `event_id`
- **VERIFIED BY**: `listing` `internal/store` `TestRelayedRecordKeepsEnvelopeBytes`

#### Scenario: Relayer runs without any enable variable
- **WHEN** the service starts with `ENV=local` and no `OUTBOX_ENABLED` or `KAFKA_ENABLED` and a listing is created
- **THEN** the row is `published` and the record is on `listing.events` within 10 s
- **VERIFIED BY**: `listing` `internal/app` `TestRunRelaysOutbox`

### Requirement: Published outbox rows are purged after 7 days

The service SHALL purge `outbox_events` rows with `status = 'published'` older than 7 days by calling the SDK `outbox.Store.Purge` on a schedule inside the service process (a lifecycle component started by `app.Run`, with no enable variable). Rows that are `pending` or `failed` SHALL never be purged, whatever their age.

#### Scenario: Outbox purge: Published rows older than 7 days are deleted
- **WHEN** the purge runs over `published` rows aged 8 days and 6 days and a `pending` row and a `failed` row, both aged 8 days
- **THEN** only the 8-day `published` row is deleted and the other 3 rows remain
- **VERIFIED BY**: `listing` `internal/store` `TestPurgeDeletesOnlyOldPublishedRows`

#### Scenario: Outbox purge: The service runs the purge on its schedule
- **WHEN** the service runs with the purge interval set by the test seam to 200 ms and an 8-day-old `published` row exists
- **THEN** the row is deleted within 5 s without any call from the test
- **VERIFIED BY**: `listing` `internal/app` `TestRunPurgesPublishedOutboxRows`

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

### Requirement: A refused listing write names its cause

A refusal of the listing service for a state or a limit SHALL carry an `ErrorInfo` of domain `listing` whose reason
names that cause alone, with the limit as metadata where the rule has one.

#### Scenario: A locked listing is refused as locked

- **WHEN** the owner updates a banned listing
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `LISTING_LOCKED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestLockedListingNamesItsCause`

#### Scenario: A removed reserved variant is refused as reserved

- **WHEN** a write would remove a variant that holds a reservation
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `VARIANT_RESERVED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestRemovedReservedVariantNamesItsCause`

#### Scenario: A stock change below zero is refused as such

- **WHEN** a stock change would leave less than zero
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `STOCK_BELOW_ZERO`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestStockBelowZeroNamesItsCause`

### Requirement: Listing text and codes are checked in the service and the table

A listing SHALL have a trimmed title of 1 to 200 characters, a description of at most 5,000, the currency VND (an empty
one is stored as VND), variant SKUs that are empty or match `[A-Za-z0-9._-]{1,64}`, and variant images that are empty or
a key of the upload service.

#### Scenario: A value outside the rules is refused with its reason

- **WHEN** a seller creates a listing with a value outside these rules
- **THEN** the call fails with the reason of that rule and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateRefusalsNameTheirCause`

#### Scenario: Stored text is trimmed

- **WHEN** a seller creates a listing with spaces around the title and a SKU and no currency
- **THEN** both are stored trimmed and the currency is VND
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestCreateStoresTrimmedTextAndVND`

#### Scenario: Old rows are cleaned before the checks

- **WHEN** migration 0007 runs on rows that break a rule
- **THEN** they are cut, emptied or mapped and the checks are in place
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestMigrationCleansRowsBeforeTheChecks`, `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestCodeChecksListTheGoCodes`

### Requirement: A seller uses a SKU once

A non-empty SKU SHALL belong to at most one variant of a seller.

#### Scenario: A used SKU is refused

- **WHEN** a seller writes a variant with a SKU of another of their variants
- **THEN** the write is refused with `SKU_TAKEN`, another seller may use it, and two variants of one listing can swap theirs
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestSKUIsUniquePerSeller`

### Requirement: A category must exist

A listing write that names a category SHALL be refused when the category does not exist.

#### Scenario: An unknown category is refused

- **WHEN** a seller creates or updates a listing with a category id that does not exist
- **THEN** the write is refused with `CATEGORY_UNKNOWN`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/constraints_pg_test.go` `TestUnknownCategoryIsRefused`, `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestUnknownCategoryNamesItsCause`
