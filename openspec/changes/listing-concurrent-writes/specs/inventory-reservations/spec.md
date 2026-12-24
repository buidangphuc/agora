## MODIFIED Requirements

### Requirement: Stock changes are announced in the same transaction

Every reserve, release and TTL sweep that changes stock SHALL write one `ListingStockChanged` event per affected listing
to the `listing` outbox inside the same transaction as the stock change, carrying the listing's stock after the
change (and the affected variant's stock when a variant changed), relayed as an `EventEnvelope` to `listing.events`
keyed by `listing_id`. A rolled-back change and an idempotent no-op (repeated reserve, repeated or unknown release,
commit) SHALL write no event. The transaction SHALL lock the listing row before it changes stock, also when only a variant
changes, so that the event with the newest `occurred_at` carries the stored base stock. A sweep SHALL lock its listings in
id order.

#### Scenario: A checkout announces the listing's new stock

- **WHEN** a buyer checks out quantity 2 of a listing with stock 10
- **THEN** a `ListingStockChanged` envelope keyed by that listing id with stock 8 appears on `listing.events`
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/stock_events_test.go` `TestRunAnnouncesEveryStockChangeOnListingEvents`; `contexts/catalog/listing/internal/store/pg_stock_events_test.go` `TestPG_StockEvents_RealChangesOnly`

#### Scenario: A cancel announces the restored stock

- **WHEN** the buyer then cancels that order
- **THEN** a later `ListingStockChanged` envelope for the listing with stock 10 appears on `listing.events`
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/stock_events_test.go` `TestRunAnnouncesEveryStockChangeOnListingEvents`; `contexts/catalog/listing/internal/store/pg_stock_events_test.go` `TestPG_StockEvents_RealChangesOnly`

#### Scenario: A returned variant announces the committed base stock
- **GIVEN** a base reserve of 2 on a listing with base stock 10 has built its event and is not committed
- **WHEN** a reservation on a variant of that listing is released, and in a second case swept, and then both commit
- **THEN** the `ListingStockChanged` with the newest `occurred_at` carries base stock 8
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/stock_event_order_pg_test.go` `TestPG_StockEvents_VariantReturnDuringABaseReserveAnnouncesTheCommittedBaseStock`

#### Scenario: A sweep and a seller hold never deadlock
- **GIVEN** expired reservations on listings L2 and L1, reserved in that order
- **WHEN** the sweep runs while another transaction holds the lock of L1
- **THEN** the sweep waits for L1 without holding L2, and releases both reservations afterwards
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/stock_event_order_pg_test.go` `TestPG_SweepLocksListingsInIDOrderSoASellerHoldCannotDeadlockWithIt`
