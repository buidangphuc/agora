## ADDED Requirements

### Requirement: The old shipment is gone from the contract

The contract SHALL NOT declare `CreateShipment`, `GetShipmentTracking`, their messages, `Shipment`, `ShipmentCheckpoint` or `ShipmentStatus`. `UpdateOrderStatusRequest.tracking_number`, `OrderShipped.carrier` and `NotificationParams.carrier_name` SHALL be gone with their numbers and names reserved. A seller SHALL hand an order over with `UpdateOrderStatus` to `SHIPPED` only; `logistics` owns the parcel.

#### Scenario: Old shipment: The contract declares none of it
- **WHEN** the descriptors of `order.proto` and `notification.proto` are read
- **THEN** the two RPCs, the six messages and the enum do not exist, and the three fields do not exist and are reserved
- **VERIFIED BY**: `contracts/platform/order/v1/old_shipment_contract_test.go` `TestTheOldShipmentIsGone`
