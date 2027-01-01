## ADDED Requirements

### Requirement: A hand-over gives the order one parcel code

`UpdateOrderStatus` to `Shipped` SHALL, in ONE store transaction, move the order to `Shipped` with the compare-and-set write (from `Paid`, or from `Pending` only when the order is cash-on-delivery) and write the `OrderShipped` outbox row. For an order in any other status, or a `Pending` order that is not cash-on-delivery, the call SHALL fail with `FAILED_PRECONDITION` and leave the order unchanged. A failure of the outbox write SHALL roll the status change back.

`order` SHALL make the parcel code (`CC`, 9 random digits and a Luhn digit) and store it on the order and in the event. A code that is already in use SHALL be replaced by a new one and the whole transaction repeated, at most 5 transactions in total, after which the call SHALL fail with `INTERNAL`. No other failure SHALL be repeated. The database of `order` SHALL NOT hold the tables `shipments` and `shipment_checkpoints`. The down migration that brings the rollback to the version before SHALL create both again, empty, as the first migration did, with the rights of the login of the service.

#### Scenario: Shipping a cancelled order is refused
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for an order the buyer has cancelled
- **THEN** the call fails with `failed_precondition`, no `OrderShipped` row exists and the order is still `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestAnOrderThatCannotShipIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Paid` order
- **THEN** the order is `Shipped` and the buyer reads the parcel code as `tracking_number`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestAnOrderShipsOnce`; `contexts/ordering/order/internal/rpc/order_test.go` `TestTheBuyerReadsTheParcelCode`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a user who is not the order's seller and holds no `order.edit` calls `UpdateOrderStatus` to `Shipped`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestAStrangerCannotShip`

#### Scenario: Hand-over: Every way of shipping makes one parcel code
- **WHEN** two orders are handed over
- **THEN** each order and its `OrderShipped` event hold the same code of the form `CC` and 10 digits with a right check digit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestEveryHandOverMakesOneCode`

#### Scenario: Hand-over: No shipment is written
- **WHEN** the seller ships an order
- **THEN** one `OrderShipped` row holds the code of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAHandOverWritesNoShipment`

#### Scenario: Hand-over: A taken code is made again
- **WHEN** the code that is made is already held by another order
- **THEN** a new code is made and one `OrderShipped` row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestATakenCodeIsMadeAgain`

#### Scenario: Hand-over: A lost claim is not repeated
- **WHEN** the compare-and-set write of the hand-over is lost
- **THEN** the call fails and the transaction runs once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestALostClaimIsNotRepeated`

#### Scenario: Drop shipments: The tables go and a rollback brings them back
- **WHEN** the database of `order` is migrated up, its last migration is reversed and it is migrated up again
- **THEN** the two tables are gone, then back with the columns, constraints, indexes and rights they had, then gone
- **VERIFIED BY**: `contexts/ordering/order/internal/store/migration_test.go` `TestTheShipmentTablesGoAndComeBack`

## REMOVED Requirements

### Requirement: A hand-over gives the order a parcel code made by order

**Reason**: Its scenario about the tracking code of a shipment row and its words about the kept tables no longer hold, because the tables are dropped.

**Migration**: "A hand-over gives the order one parcel code" replaces it.
