# inventory-reservations Specification

## Purpose
Defines how `listing` reserves, commits, releases and expires stock, and what `order` must do with a
reservation, so that a placed order keeps its stock and a failed or cancelled one gives it back exactly once.

## Requirements

### Requirement: A reservation has one lifecycle owned by listing

`listing` SHALL record every stock decrement as a reservation keyed by a caller-supplied `reservation_id`, with
exactly one status out of `active`, `committed` and `released`, moving only `active → committed`, `active → released` or
`committed → released`. Stock SHALL be decremented once when the reservation is created. It SHALL be incremented when the
reservation moves to `released`, at most once, and when units of a `committed` reservation come back, which changes neither
its status nor its quantity. Over its life a reservation SHALL never give back more units than it took. Reserving again under the id
of an `active` or `committed` reservation SHALL succeed without changing stock; reserving under the id of a `released`
reservation SHALL fail with `FAILED_PRECONDITION` and leave stock unchanged; reserving without a `reservation_id` SHALL
fail with `INVALID_ARGUMENT`. Stock SHALL never be negative.

#### Scenario: A checkout holds the ordered quantity exactly once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/checkout_sequence_test.go` `TestCheckoutCallSequence`; `contexts/catalog/listing/internal/listing/reservation_test.go` `TestReserveStockIdempotent`

- **WHEN** a buyer checks out quantity 2 of a listing whose stock is 10 through the gateway
- **THEN** the listing's stock read through the gateway is 8

### Requirement: Committing a reservation makes its stock permanent

`listing` SHALL expose `CommitReservation`, idempotent on `reservation_id`: an `active` reservation becomes
`committed`; a `committed` one succeeds unchanged; a `released` one fails with `FAILED_PRECONDITION`; an unknown one fails
with `NOT_FOUND`; an empty id fails with `INVALID_ARGUMENT`. Only an `active` reservation SHALL be restored by the TTL
sweep, so a committed reservation keeps its stock until it is explicitly released. The RPC SHALL require the same service
authority as the other stock RPCs. `order` SHALL commit every reservation of a checkout before it places any of its
orders, and SHALL NOT place an order whose commit failed.

#### Scenario: A placed order keeps its stock after the reservation TTL

- **WHEN** a buyer checks out quantity 2 of a listing with stock 10, and more than the configured reservation TTL plus
  two sweep intervals of both services pass
- **THEN** the listing's stock read through the gateway is still 8 and the order is still `Pending`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/checkout_sequence_test.go` `TestCheckoutCallSequence`; `contexts/ordering/order/internal/order/sweep_test.go` `TestSweep_NeverTouchesACompletedSaga`; `contexts/ordering/order/internal/order/lifecycle_test.go` `TestExpirySkipsCodOrder`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_CommittedReservationSurvivesSweep`

### Requirement: Release is idempotent on reservation_id

`listing` SHALL release stock only by `reservation_id`, restoring the quantity stored on that reservation (never a
caller-supplied quantity) less the units that came back before, exactly once. A repeated release, a release of a reservation the TTL sweep already returned,
and a release of an unknown id SHALL succeed without changing stock. A release without a `reservation_id` SHALL fail with
`INVALID_ARGUMENT`. The TTL sweep and a release of the same reservation SHALL never both restore its stock.

#### Scenario: A failed checkout returns its stock once even after the TTL sweep

- **WHEN** a buyer's two-seller checkout fails because the second seller's item is out of stock, and more than the
  configured reservation TTL plus two sweep intervals then pass
- **THEN** the first seller's listing stock read through the gateway equals its stock before the checkout
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/reservation_test.go` `TestSweepOnlyRestoresActiveReservations`

#### Scenario: A cancelled order's stock is returned once even after the TTL sweep
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/reservation_test.go` `TestSweepOnlyRestoresActiveReservations`; `contexts/ordering/order/internal/order/sweep_test.go` `TestSweep_ReleasesReservationsOfCancelledOrders`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_ReleaseReservation`

- **WHEN** a buyer cancels a `Pending` order for quantity 2 of a listing with stock 10, and more than the configured
  reservation TTL plus two sweep intervals then pass
- **THEN** the listing's stock read through the gateway is 10

#### Scenario: Stock return: A release after a part came back restores the rest

- **WHEN** one of three units of a committed reservation came back, and the reservation is then released twice
- **THEN** the stock rises by 2 with the first release and not with the second
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAReleaseRestoresOnlyTheRest_Postgres`

#### Scenario: Stock return: A release that waited counts the units that came back

- **WHEN** a return of 1 of 3 units holds the reservation and is not committed yet, a release of it starts and waits, and the return then commits
- **THEN** the release restores 2 units and the stock has the 3 units once
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAReleaseThatWaitedCountsTheReturnedUnits_Postgres`

### Requirement: Reservation lifetime and sweep cadence are configurable

`listing` and `order` SHALL each read `RESERVATION_TTL` (default `15m`) and `RESERVATION_SWEEP_INTERVAL`
(default `1m`) as Go durations, document both in `.env.example`, and log the effective values when the sweeper starts.
A missing, unparsable or non-positive value SHALL fall back to the default with a logged warning and SHALL NOT stop the
service from starting.

#### Scenario: An invalid reservation TTL falls back to the default

- **WHEN** the `listing` image is started with `RESERVATION_TTL=banana` and `RESERVATION_SWEEP_INTERVAL=0s`
- **THEN** it starts, logs a warning naming each variable, and logs the effective TTL `15m0s` and interval `1m0s`
- **VERIFIED BY**: `contexts/catalog/listing/internal/config/config_test.go` `TestReservationInvalidFallsBackWithWarning`

#### Scenario: The e2e stack runs the sweeper on the configured short cadence

- **WHEN** the stack is started with the e2e overlay that sets a short `RESERVATION_TTL` and `RESERVATION_SWEEP_INTERVAL`
  for `listing` and `order`
- **THEN** each service logs the overlay values as its effective reservation TTL and sweep interval

### Requirement: Stock changes are announced in the same transaction

Every reserve, release, return of units and TTL sweep that changes stock SHALL write one `ListingStockChanged` event per affected listing
to the `listing` outbox inside the same transaction as the stock change, carrying the listing's stock after the
change (and the affected variant's stock when a variant changed), relayed as an `EventEnvelope` to `listing.events`
keyed by `listing_id`. A rolled-back change and an idempotent no-op (repeated reserve, repeated or unknown release,
repeated return of units, commit) SHALL write no event. The transaction SHALL lock the listing row before it changes stock, also when only a variant
changes, so that the event with the newest `occurred_at` carries the stored base stock. A sweep and a return of units SHALL lock their listings in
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

#### Scenario: Stock return: One event for each listing

- **WHEN** units of two lines of one listing and of one line of another come back in one call, and the call is repeated
- **THEN** each listing has one `ListingStockChanged` with its new stock, the repeat writes none, and a call that is refused writes none
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAReturnOfUnitsIsAnnouncedOncePerListing_Postgres`

### Requirement: Only a published listing can be reserved

`ReserveStock` with a new `reservation_id` SHALL succeed only when the listing's status is `published`; any other status (`draft`, `pending_review`, `rejected`, `banned`, `held`) SHALL fail `FAILED_PRECONDITION` with stock unchanged and no reservation row. The status SHALL be read under a row lock held until the reservation commits, so a ban or unpublish committed before the reservation's decrement is seen. A retry of an existing `reservation_id` with the same listing, variant and quantity SHALL stay a no-op whatever the listing's status now is. The held-listing rules of `seller-enforcement-hold` are a subset of this rule.

#### Scenario: A non-published listing cannot be reserved
- **GIVEN** five listings with stock 5 in status `draft`, `pending_review`, `rejected`, `banned` and `held`
- **WHEN** the order service reserves 1 unit of each with a new reservation id
- **THEN** each call fails `FAILED_PRECONDITION`, every stock stays 5 and no reservation row exists
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/stock_delta_pg_test.go` `TestPG_ReserveStockIdempotent_NonPublishedRefused`; `contexts/ordering/order/internal/order/saga_test.go` `TestCreateOrders_DeclinedReserveFailsCheckoutWithoutOrder`; `contexts/catalog/listing/internal/rpc/rename_and_reserve_contract_test.go` `TestReserveStockOfANonPublishedListingAnswersNotReservable`; `contexts/ordering/order/internal/rpc/reserve_refusal_test.go` `TestReserveNotReservableIsADecline`

#### Scenario: A published listing is reserved
- **WHEN** the order service reserves 2 units of a published listing with stock 5
- **THEN** the call succeeds and the stock is 3
- **VERIFIED BY**: `listing` `internal/rpc` `TestReserveStock_Success`

#### Scenario: A retry after the listing left published stays a no-op
- **GIVEN** an active reservation R of 2 units on a published listing, and the listing is then banned
- **WHEN** the order service retries `ReserveStock` with R and the same listing and quantity
- **THEN** the call succeeds and the stock is unchanged by the retry
- **VERIFIED BY**: `listing` `internal/store` `TestPG_ReserveStockIdempotent_NonPublishedExistingIDNoop`

#### Scenario: A ban committed first wins over a concurrent reserve
- **WHEN** a ban of a published listing and a reserve of it run concurrently
- **THEN** either the reserve completes before the ban, or it fails `FAILED_PRECONDITION`, and no reservation exists on a banned listing that was created after the ban committed
- **VERIFIED BY**: `listing` `internal/store` `TestPG_ReserveRacingBanNeverReservesBannedListing`

#### Scenario: Reserve stays service-only
- **WHEN** a user principal calls `ReserveStock` on a published listing
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `listing` `internal/rpc` `TestReserveStock_UserPrincipalDenied`

### Requirement: Units of a committed reservation can come back

`listing` SHALL expose `ReturnStock`, which adds named units of committed reservations to the stock of their listing or variant, for all named reservations or for none. It SHALL be idempotent on the key of the caller: a repeat with the same key and the same units SHALL succeed and change nothing, and the same key with other units SHALL fail with `FAILED_PRECONDITION`. Over all keys the units of a reservation SHALL never pass its quantity; a call that would SHALL fail with `FAILED_PRECONDITION` and change nothing. A reservation that is active or released SHALL be refused in the same way, and an unknown one with `NOT_FOUND`. The status of the listing SHALL NOT matter and SHALL NOT change. When the listing or the variant was deleted, the return SHALL be recorded and succeed without a change of stock. Only a service principal with `listing.write` SHALL be able to call it.

#### Scenario: Stock return: Units come back once

- **WHEN** a committed reservation of 3 units gets a return of 1 unit with the key K1 twice and eight times at once, and then two calls with the keys K2 and K3 for 2 units each at the same time
- **THEN** the stock rises by 1 for K1 and by 2 for one of the two others, the other fails with `FAILED_PRECONDITION`, and the reservation is still committed with the quantity 3
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestUnitsComeBackOnce_Postgres`

#### Scenario: Stock return: A key stands for its units

- **WHEN** K1 returned 1 unit of a reservation, and K1 is sent with 2 units, with another reservation, and with both reservations
- **THEN** each fails with `FAILED_PRECONDITION` and no stock changes
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAKeyStandsForItsUnits_Postgres`

#### Scenario: Stock return: All or none

- **WHEN** a call names a committed reservation, and beside it in one case an active, in one a released and in one an unknown reservation, and in one more units than are left
- **THEN** the call fails with `FAILED_PRECONDITION`, or `NOT_FOUND` for the unknown one, and the first reservation gives nothing back
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAReturnOfUnitsIsAllOrNone_Postgres`

#### Scenario: Stock return: A product that is gone takes no stock

- **WHEN** units come back to a listing that is hidden, to one that is banned, to a deleted listing and to a deleted variant
- **THEN** the first two have the units and keep their status, and the last two calls succeed without a change of stock and without an event
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/return_stock_pg_test.go` `TestAProductThatIsGoneTakesNoStock_Postgres`

#### Scenario: Stock return: Only the order service returns units

- **WHEN** a visitor, the seller of the listing with `listing.write`, a service without the scope and a service with it call, and the last one also without a key, without an item, with 201 items, with a reservation named twice and with 0 units
- **THEN** the first gets `UNAUTHENTICATED`, the next two `PERMISSION_DENIED`, the right call succeeds, and the malformed ones fail with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/return_stock_test.go` `TestOnlyAServiceReturnsUnits`

#### Scenario: Stock return: Nothing is lost or made

- **WHEN** random reserves, commits, returns of units, releases and sweeps of several listings run in parallel
- **THEN** the stock plus the units that live reservations hold stays the same, no stock is negative, and no call ends in a deadlock
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/reservation_property_pg_test.go` `TestReturnsKeepTheUnits_Postgres`
