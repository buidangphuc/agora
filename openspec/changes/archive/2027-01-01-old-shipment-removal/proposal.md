## Why

`logistics` owns the parcel. `CreateShipment`, `GetShipmentTracking` and the shipment rows of `order` are a second, unused way to hand an order over. No app, e2e step or seed tool calls either RPC or sends a tracking code.

## What Changes

- **BREAKING** The two RPCs, their messages, `ShipmentStatus`, `UpdateOrderStatusRequest.tracking_number`, `OrderShipped.carrier` and `NotificationParams.carrier_name` leave the contract.
- A seller hands an order over with `UpdateOrderStatus` to `SHIPPED` only.
- `order` no longer reads or writes `shipments` and `shipment_checkpoints`. The tables stay: the version before this one inserts into them, so a rollback needs them. The next release drops them and removes the `ENUM_NO_DELETE` exception of `buf.yaml`.
- The refusal `TRACKING_CODE_NOT_ACCEPTED` is gone with the fields that raised it.

## Capabilities

### Modified Capabilities

- `order-lifecycle-contract`, `order-lifecycle-guards`, `order-read-access`, `order-admin-audit`, `order-staff-access`, `order-service-runtime`, `buyer-notifications`, `typed-app-values`

## Non-functional requirements

- A hand-over makes one write less; no new call, store or setting.
- Rollback to the previous version keeps working: no migration, and the tables stay.
- The unique index `orders_tracking_number_key` alone keeps parcel codes unique.

## Data classification

No new data. One read of parcel data is removed; the rows that stay hold no personal data.

## Threat model

- Surface shrinks: one read of shipment data and one write path are removed.
- `UpdateOrderStatus` keeps its access check and its audit before the change.
- An old client that still sends `tracking_number` sends an unknown field, which is ignored; `order` makes the code, so a caller cannot choose one.
- Rows of `shipments` hold no personal data and are not served any more.

## Impact

`contracts`, `order`, the gateway forwarders, the web contract views, the admin and seller refusal texts, README and manifests.
