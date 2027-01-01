## MODIFIED Requirements

### Requirement: Status changes are compare-and-set

Every status write (`UpdateOrderStatus`, `CancelOrder`, `ForceFailSaga`, `CreateShipment` and the payment consumer)
SHALL apply only if the order is still in one of the statuses the transition allows at the moment of the write, decided
by the write itself and not by an earlier read. Of two racing conflicting writes exactly one SHALL succeed and the other
SHALL fail with `FAILED_PRECONDITION` (or, for the consumer, be ignored). Writes that already emit an outbox event with
the transition (`Paid`, `Shipped`) SHALL keep doing so in the same transaction, and `UpdateOrderStatus` to `Shipped` SHALL now emit `OrderShipped` too. For `CreateShipment` that transaction
SHALL also contain the shipment row, without a checkpoint, so the status write, the shipment and the `OrderShipped` row
commit together or not at all. The database SHALL reject any `orders.status` outside `Pending..Cancelled`
(`orders_status_check`).

#### Scenario: Concurrent cancels restore stock once

- **WHEN** a buyer sends two `CancelOrder` calls for the same `Pending` order (quantity 2, listing stock 8) at the same time
- **THEN** exactly one succeeds, the other fails with `failed_precondition`, and the listing's stock is 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_ConcurrentCancelsReleaseOnce`; `contexts/ordering/order/internal/store/status_cas_test.go` `TestUpdateOrderStatusFrom_Postgres`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_ReleaseReservation`

#### Scenario: A cancel racing a shipment applies exactly one of them

- **WHEN** the seller ships a `Paid` order while its buyer cancels it at the same time
- **THEN** exactly one call succeeds; the order is `Shipped` with stock unchanged, or `Cancelled` with its stock restored once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/status_cas_test.go` `TestUpdateOrderStatusFrom_Postgres`

#### Scenario: Fulfilment: A duplicate tracking code leaves the order unshipped
- **WHEN** every one of the 5 parcel codes made for the `CreateShipment` of a `Paid` order is already in use
- **THEN** the call fails, the order is still `Paid` without a code and no shipment row and no `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestFiveTakenCodesGiveUp`; `contexts/ordering/order/internal/rpc/shipment_guard_test.go` `TestFiveTakenCodesAnswerInternal`

#### Scenario: Fulfilment: Status, shipment, checkpoints and outbox row commit together
- **WHEN** the seller ships a `Paid` order
- **THEN** the order status `Shipped`, one shipment row without a checkpoint and one `OrderShipped` outbox row are all visible after the same single transaction, and when the outbox write is forced to fail none of them is present
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_OutboxSameTransaction_Postgres`

#### Scenario: Fulfilment: A losing status write creates no shipment
- **WHEN** the buyer's cancel wins the compare-and-set while the seller's `CreateShipment` runs for the same order
- **THEN** the seller's call fails with `failed_precondition` and no shipment row exists
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

## REMOVED Requirements

### Requirement: Shipment creation moves the order through the table
**Reason**: a seller no longer types a tracking code and there is no default carrier.
**Migration**: "A shipment hands the order over with a code made by order".

## ADDED Requirements

### Requirement: A shipment hands the order over with a code made by order

`CreateShipment` and `UpdateOrderStatus` to `Shipped` SHALL, in ONE store transaction, move the order to `Shipped` with the compare-and-set write (from `Paid`, or from `Pending` only when the order is cash-on-delivery), insert the shipment and write the `OrderShipped` outbox row. The shipment SHALL be created only if the status write won. For an order in any other status, or a `Pending` order that is not cash-on-delivery, the call SHALL fail with `FAILED_PRECONDITION`, create no shipment and leave the order unchanged. A failure of the shipment insert or of the outbox write SHALL roll the status change back.

`order` SHALL make the parcel code (`CC`, 9 random digits and a Luhn digit) and store it on the order, on the shipment and in the event. A code that is already in use SHALL be replaced by a new one and the whole transaction repeated, at most 5 transactions in total, after which the call SHALL fail with `INTERNAL`. No other failure SHALL be repeated. A `tracking_code` or `tracking_number` that is not blank SHALL be refused with `INVALID_ARGUMENT` / `TRACKING_CODE_NOT_ACCEPTED` after the access check and before the audit, on `UpdateOrderStatus` for every target status. The `carrier` of a request SHALL be ignored. The shipment SHALL have no carrier and no checkpoint.

#### Scenario: Shipping a cancelled order is refused

- **WHEN** the seller calls `CreateShipment` for an order the buyer has cancelled
- **THEN** the call fails with `failed_precondition`, no shipment exists for the order, and the order is still `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `CreateShipment` for their `Paid` order
- **THEN** the order is `Shipped`, the parcel code is returned as `tracking_code` and `GetShipmentTracking` by order id returns the shipment without a checkpoint
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_PaidOrderShips`; `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_Shipment`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a buyer who is not the order's seller and not an admin calls `CreateShipment`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentStrangerDenied`

#### Scenario: Fulfilment: The tracking code is optional in the database
- **WHEN** shipments with and without a tracking code are stored for an order
- **THEN** several shipments without a tracking code are accepted and a second shipment with an existing code is rejected
- **VERIFIED BY**: `order` `internal/store` `TestShipmentTrackingCodeIsOptionalAndUnique`

#### Scenario: Hand-over: Every way of shipping makes one parcel code
- **WHEN** one order is shipped with `CreateShipment` and another with `UpdateOrderStatus`
- **THEN** each order, its shipment and its `OrderShipped` event hold the same code of the form `CC` and 10 digits with a right check digit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestEveryHandOverMakesOneCode`

#### Scenario: Hand-over: There is no carrier and no checkpoint
- **WHEN** the seller ships an order
- **THEN** the shipment and the event name no carrier and the shipment has no checkpoint
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAHandOverHasNoCarrierAndNoCheckpoint`

#### Scenario: Hand-over: A typed tracking code is refused
- **WHEN** the seller or staff send a tracking code with `CreateShipment`, or a tracking number with `UpdateOrderStatus` to `Shipped` or `Completed`
- **THEN** the call fails with `TRACKING_CODE_NOT_ACCEPTED`, no audit call is made and the order is unchanged; a blank code and a carrier alone are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/shipment_guard_test.go` `TestATypedCodeIsRefused`

#### Scenario: Hand-over: A taken code is made again
- **WHEN** the code that is made is already held by another order or shipment
- **THEN** a new code is made and one shipment and one `OrderShipped` row exist
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestATakenCodeIsMadeAgain`

#### Scenario: Hand-over: A lost claim is not repeated
- **WHEN** the compare-and-set write of the hand-over is lost
- **THEN** the call fails and the transaction runs once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestALostClaimIsNotRepeated`
