## MODIFIED Requirements

### Requirement: A seller is notified once per downward crossing of the low-stock threshold

`notification` SHALL record `seller_id`, `title` and a `low` flag per listing in durable state: `ListingChanged` (not DELETED) SHALL upsert `seller_id` and `title`, and SHALL set `low` to `snapshot stock <= LOW_STOCK_THRESHOLD` on every snapshot, without notifying. `ListingChanged` with change_type DELETED SHALL delete the listing's state, without notifying. When it consumes `ListingStockChanged` for a listing with state, it SHALL compare `stock <= LOW_STOCK_THRESHOLD` (default 5) with `low`: on false to true it SHALL create one `NOTIFICATION_TYPE_SYSTEM` notification for the stored `seller_id`, with the code `NOTIFICATION_CODE_LISTING_LOW_STOCK_SELLER` and the params `listing_id`, `listing_title` and `stock`, linking to `/seller/{listing_id}/edit`, and then set `low`; on true to false it SHALL clear `low` without notifying. A `ListingStockChanged` for a listing with no state SHALL create no notification and store nothing. `low` SHALL be advanced only after the notification succeeded.

#### Scenario: Order work: Stock falling to the threshold notifies the seller once
- **WHEN** listing "L1" of seller "S1" is known with stock 8 and a `ListingStockChanged` with stock 5 is consumed
- **THEN** seller "S1" has exactly one low-stock notification with link_url `/seller/L1/edit`, and its params hold the listing title and the stock 5
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockCrossingNotifiesSeller`

#### Scenario: Order work: Stock staying at or below the threshold does not repeat
- **WHEN** after the crossing to 5, `ListingStockChanged` events with stock 4 and then 2 are consumed
- **THEN** the seller still has exactly one low-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockNoRepeatWhileLow`

#### Scenario: Order work: A fall after a rise above the threshold notifies again
- **WHEN** after the crossing, stock rises to 6 (event consumed) and then falls to 3 (event consumed)
- **THEN** the seller has exactly two low-stock notifications
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockRearmsAfterRiseAboveThreshold`

#### Scenario: Order work: Stock above the threshold creates nothing
- **WHEN** listing "L1" is known with stock 20 and `ListingStockChanged` events with stock 12 and 6 are consumed
- **THEN** no low-stock notification exists for the seller
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockAboveThresholdCreatesNothing`

#### Scenario: Order work: A listing seen first with low stock does not notify
- **WHEN** a `ListingChanged` snapshot of a new listing with stock 3 is consumed
- **THEN** no low-stock notification is created, and a later `ListingStockChanged` with stock 2 creates none either
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockSeedLowDoesNotNotify`

#### Scenario: Order work: A restock through a listing edit re-arms low stock
- **WHEN** listing "L1" crossed to stock 3 (`low` true, one notification), then a `ListingChanged` snapshot with stock 20 is consumed, then a `ListingStockChanged` with stock 4 is consumed
- **THEN** the `ListingChanged` creates no notification and clears `low`, and the seller has exactly two low-stock notifications
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockRearmsOnListingChangedRestock`

#### Scenario: Order work: A deleted listing drops its low-stock state
- **WHEN** a `ListingChanged` with change_type DELETED is consumed for known listing "L1", then a `ListingStockChanged` with stock 1 is consumed for "L1"
- **THEN** the state row for "L1" no longer exists, no notification is created and the handler returns no error for either event
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockDeletedListingDropsState`; `notification` `internal/store` `TestPostgresLowStockStoreDelete`

#### Scenario: Order work: A stock event for an unknown listing is ignored
- **WHEN** a `ListingStockChanged` with stock 1 is consumed for a listing with no stored state
- **THEN** no notification is created, no state row is stored and the handler returns no error
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockUnknownListingIgnored`

#### Scenario: Order work: A failed low-stock notification re-detects on redelivery
- **WHEN** creating the low-stock notification fails with a database error, and the event is redelivered after recovery
- **THEN** the first call returns a non-permanent error with `low` still false, and the redelivery creates exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockFailureRedetectsOnRedelivery`

#### Scenario: Order work: The notification goes to the listing's owner only
- **WHEN** seller "S1"'s listing "L1" crosses the threshold while another seller "S2" owns a listing "L2" above it
- **THEN** only seller "S1" has a low-stock notification and the other seller "S2" has none
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockOnlyOwnerNotified`

#### Scenario: Order work: The threshold is configurable
- **WHEN** the consumer is built with LOW_STOCK_THRESHOLD 10 and a known listing falls from 12 to 10
- **THEN** the seller has exactly one low-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockConfiguredThreshold`; `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: Order work: An invalid threshold value fails startup
- **WHEN** `LOW_STOCK_THRESHOLD` is set to "-1" or "abc"
- **THEN** config loading returns an error and the service does not start
- **VERIFIED BY**: `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: Order work: Low-stock state survives a restart
- **WHEN** a crossing was recorded (`low` true) and the consumer restarts with the Postgres store, then a `ListingStockChanged` with stock 4 is consumed
- **THEN** no second notification is created
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockStateSurvivesRestart`

#### Scenario: Order work: Selling stock down notifies the seller once end to end
- **WHEN** a seller's listing with stock 6 is bought down by a buyer's order of 2 units (stock 4) and then of 1 unit (stock 3)
- **THEN** the seller's `ListNotifications` returns exactly one low-stock notification for that listing
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_test.go` `TestLowStockNoRepeatWhileLow`, `contexts/messaging/notification/internal/events/listing_test.go` `TestLowStockCrossingNotifiesSeller`
