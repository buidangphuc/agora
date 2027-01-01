# stock-reconciliation Specification

## Purpose
The comparison of reservations in `listing` with the orders that hold them: its two rules and the call it reads with.

## Requirements

### Requirement: The stock of an order is compared across order and listing

`order` SHALL compare the reservations of the orders that changed in the period, and of every item that is still open, with `listing`, by the rules below. The subject is `<order id>/<reservation id>`. Schedule, two-run rule, lock, gauges and command SHALL be those of `money-reconciliation`.

| Rule | Holds when |
|---|---|
| `cancelled_order_stock` | the reservation of a `CANCELLED` order is released or unknown in `listing`, unless it is written off |
| `live_order_stock` | the reservation of any other order, and a written-off one, is committed in `listing` with the same quantity |

#### Scenario: Stock reconciliation: Matching reservations give no item
- **WHEN** a paid order has a committed reservation and a cancelled order a released one
- **THEN** nothing is found
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestMatchingReservationsGiveNoItem`

#### Scenario: Stock reconciliation: Lost stock is found
- **WHEN** a cancelled order still has a committed reservation in `listing`
- **THEN** `cancelled_order_stock` names the order and the reservation
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestLostStockIsFound`

#### Scenario: Stock reconciliation: Stock sold twice is found
- **WHEN** the reservation of a shipped order is released, unknown or has another quantity in `listing`
- **THEN** `live_order_stock` names each of them
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestStockSoldTwiceIsFound`

#### Scenario: Stock reconciliation: An open item outside the period is looked at again
- **WHEN** an item is open for an order that did not change in the period, and its reservation is right by now
- **THEN** the run does not find it and closes the item
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestAnOpenItemOutsideThePeriodIsLookedAtAgain`

#### Scenario: Stock reconciliation: An unreachable listing service fails the run
- **WHEN** `listing` does not answer
- **THEN** the check returns an error and no difference
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestAnUnreachableListingServiceFailsTheRun`

#### Scenario: Stock reconciliation: A lost parcel gives no item
- **WHEN** the reservation of a cancelled order is written off and committed in `listing`
- **THEN** nothing is found
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestALostParcelGivesNoItem`

#### Scenario: Stock reconciliation: Stock of a lost parcel given back is found
- **WHEN** a written-off reservation is released or unknown in `listing`
- **THEN** `live_order_stock` names it
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestStockOfALostParcelGivenBackIsFound`

### Requirement: Only a service reads reservations

`ListingService.BatchGetReservations` SHALL answer only a service principal with scope `listing.write`, for 1 to 200 ids.

#### Scenario: Stock reconciliation: Reservations are read by id
- **WHEN** `order` asks for an active, a committed, a released and an unknown reservation
- **THEN** it gets the first three with their status and quantity
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/batch_get_reservations_test.go` `TestReservationsAreReadByID`

#### Scenario: Stock reconciliation: Everybody else is refused
- **WHEN** a visitor, a seller and a service without the scope ask, and a service with it asks for no id and for 201 ids
- **THEN** they get `UNAUTHENTICATED`, `PERMISSION_DENIED`, `PERMISSION_DENIED` and twice `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/batch_get_reservations_test.go` `TestOnlyAServiceReadsReservations`

### Requirement: An order that hangs on the road is reported

`order` SHALL report under `undelivered_order`, with the order id as subject, every SHIPPED order without delivery that was handed over more than 14 days ago, whether or not it changed in the period.

#### Scenario: Stock reconciliation: An order that hangs on the road is found
- **WHEN** a SHIPPED order without delivery was handed over 15 days ago and did not change in the period
- **THEN** `undelivered_order` names it, not one of 13 days, a delivered or a cancelled one, and the item closes after the delivery
- **VERIFIED BY**: `contexts/ordering/order/internal/reconcile/stock_test.go` `TestAnOrderThatHangsOnTheRoadIsFound`
