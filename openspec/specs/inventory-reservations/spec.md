# inventory-reservations Specification

## Purpose
Defines how `listing` reserves, commits, releases and expires stock, and what `order` must do with a
reservation, so that a placed order keeps its stock and a failed or cancelled one gives it back exactly once.

## Requirements

### Requirement: A reservation has one lifecycle owned by listing

`listing` SHALL record every stock decrement as a reservation keyed by a caller-supplied `reservation_id`, with
exactly one status out of `active`, `committed` and `released`, moving only `active → committed`, `active → released` or
`committed → released`. Stock SHALL be decremented once when the reservation is created and incremented at most once per
reservation, only when it moves to `released`, by the quantity stored on the reservation. Reserving again under the id
of an `active` or `committed` reservation SHALL succeed without changing stock; reserving under the id of a `released`
reservation SHALL fail with `FAILED_PRECONDITION` and leave stock unchanged; reserving without a `reservation_id` SHALL
fail with `INVALID_ARGUMENT`. Stock SHALL never be negative.

#### Scenario: A checkout holds the ordered quantity exactly once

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
caller-supplied quantity) exactly once. A repeated release, a release of a reservation the TTL sweep already returned,
and a release of an unknown id SHALL succeed without changing stock. A release without a `reservation_id` SHALL fail with
`INVALID_ARGUMENT`. The TTL sweep and a release of the same reservation SHALL never both restore its stock.

#### Scenario: A failed checkout returns its stock once even after the TTL sweep

- **WHEN** a buyer's two-seller checkout fails because the second seller's item is out of stock, and more than the
  configured reservation TTL plus two sweep intervals then pass
- **THEN** the first seller's listing stock read through the gateway equals its stock before the checkout
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/reservation_test.go` `TestSweepOnlyRestoresActiveReservations`

#### Scenario: A cancelled order's stock is returned once even after the TTL sweep

- **WHEN** a buyer cancels a `Pending` order for quantity 2 of a listing with stock 10, and more than the configured
  reservation TTL plus two sweep intervals then pass
- **THEN** the listing's stock read through the gateway is 10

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
