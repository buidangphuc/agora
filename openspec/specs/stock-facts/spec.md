# stock-facts Specification

## Purpose
Defines how stock changes of `listing` reach the analytics warehouse, which units can be sold now, and how long each stock value lasted.

## Requirements

### Requirement: Every stock change is a row of stock_facts

`analytics` SHALL append one row to `stock_facts` for each sellable unit that a `ListingStockChanged` or a `ListingChanged` of `listing.events` names, with the absolute stock after the change and the time of the event. For an event with variants the units SHALL be these variants; for an event without variants the unit SHALL be the listing, with an empty `variant_id`. A `ListingChanged` with the change type DELETED SHALL add no row. A row SHALL never be changed afterwards.

#### Scenario: Stock facts: A hold of a checkout lowers the stock of one variant
- **WHEN** `analytics` reads a `ListingStockChanged` of a listing with the one variant `v1` at stock 4
- **THEN** `stock_facts` gets one row with the listing, `v1`, stock 4, `full_listing` false and the time of the event
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestAHoldGivesOneRowPerChangedVariant`

#### Scenario: Stock facts: An edit of the seller names every variant
- **WHEN** `analytics` reads a `ListingChanged` of a listing with the variants `v1` at 10 and `v2` at 0
- **THEN** `stock_facts` gets two rows with `full_listing` true, and none for the listing itself
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestAnEditGivesOneRowPerVariant`

#### Scenario: Stock facts: A listing without variants has one series
- **WHEN** `analytics` reads a `ListingChanged` and a `ListingStockChanged` of a listing without variants
- **THEN** each gives one row with an empty `variant_id`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestAListingWithoutVariantsHasOneSeries`

#### Scenario: Stock facts: A deleted listing adds no row
- **WHEN** `analytics` reads a `ListingChanged` with the change type DELETED
- **THEN** `stock_facts` does not change and the status in `listing_sellers` is LISTING_STATUS_DELETED
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestADeletedListingAddsNoStock`

#### Scenario: Stock facts: A redelivered event adds nothing
- **WHEN** the same two events are consumed twice
- **THEN** `stock_facts` holds the rows of each event once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestARedeliveredStockEventAddsNothing`

#### Scenario: Stock facts: A negative stock is refused
- **WHEN** a batch holds an event with stock -1 and a valid event of another listing
- **THEN** the first is named for the dead-letter topic without a row, and the second is stored
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestANegativeStockIsDeadLettered`

### Requirement: The offsets move only after both writes

The listing consumer SHALL store the listing rows and the stock facts of a batch before its offsets are committed. When one of the writes fails, the handler SHALL return the error, and the next try SHALL leave one copy of each row.

#### Scenario: Stock facts: A failed write is tried again
- **WHEN** the write of the stock facts fails once after the listing rows were stored
- **THEN** the batch is not committed, and after the next try both tables hold each row once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/stock_test.go` `TestAFailedStockWriteIsRetried`

### Requirement: stock_current shows the units that can be sold now

The warehouse SHALL hold a view `stock_current` with one row per unit: listing, variant, stock and the time of the last change. The newest row by event time SHALL win, whatever the order of arrival. When a listing has a full event, only the units of its newest full event SHALL be in the view.

#### Scenario: Stock facts: A late event does not win
- **WHEN** an event of 10:05 with stock 2 is stored, and after it one of 10:00 with stock 5
- **THEN** the view shows stock 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestALateStockEventDoesNotWin`

#### Scenario: Stock facts: A removed variant leaves the view
- **WHEN** the variants `v1` and `v2` are known and a newer `ListingChanged` names only `v1`
- **THEN** the view has `v1` and no longer `v2`, and the rows of `v2` stay in `stock_facts`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestARemovedVariantLeavesTheView`

#### Scenario: Stock facts: A listing that gets variants is counted by variant
- **WHEN** a listing with stock 7 and no variants is edited to have the variants `v1` and `v2`
- **THEN** the view has two rows for the variants and no row with an empty `variant_id`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestAListingThatGetsVariantsIsCountedByVariant`

### Requirement: stock_spells tells how long each stock lasted

The warehouse SHALL hold a view `stock_spells` with one row per stock fact: the unit, its stock, when it started and when it ended. A fact SHALL end at the next fact of the same unit, or at the first later full event of the listing that does not name the unit, whichever comes first. Without either the end SHALL be NULL.

#### Scenario: Stock facts: Time out of stock can be added up
- **WHEN** a unit has stock 3 at 08:00, 0 at 10:00, 5 at 13:00 and 0 at 20:00
- **THEN** its rows with stock 0 run from 10:00 to 13:00 and from 20:00 without an end
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestSpellsEndWhereTheNextBegins`

#### Scenario: Stock facts: Variants do not end the time of each other
- **WHEN** `v1` has stock 0 at 10:00 and `v2` changes at 11:00
- **THEN** the row of `v1` does not end at 11:00
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestSpellsAreKeptPerUnit`

#### Scenario: Stock facts: The time of a unit ends when it leaves the listing
- **WHEN** a listing without variants has stock 0 at 08:00, gets the variant `v1` at 10:00 and loses it at 15:00 with stock 0 again
- **THEN** the rows of the listing itself run from 08:00 to 10:00 and from 15:00 without an end, and that of `v1` ends at 15:00
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/stock_test.go` `TestASpellEndsWhenTheUnitLeavesTheListing`

### Requirement: The replay fills the stock of the past

`listing-replay` SHALL write the stock facts of every event that `listing.events` still holds, and SHALL be safe to run beside facts that the live consumer stored.

#### Scenario: Stock facts: A replay fills an empty table once
- **WHEN** `listing.events` holds five stock events, two of them already stored, and `listing-replay` runs twice
- **THEN** `stock_facts` holds the rows of the five events, each once, and a broken record between them is logged and does not end the run
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_FillsStockFactsOnce`
