## Why

The release before this one stopped reading and writing `shipments` and `shipment_checkpoints` and kept them for a rollback. Nothing uses them now.

## What Changes

- Migration `0012_drop_shipments` drops `shipment_checkpoints` and `shipments`. Its down file creates both again, empty, as `0001_initial` did.
- `platform/order/v1/order.proto` leaves the `ENUM_NO_DELETE` exception of `buf.yaml`.

## Capabilities

### Modified Capabilities

- `order-lifecycle-guards`, `order-user-erasure`

## Non-functional requirements

- No new call, store or setting.
- Rollback to the previous version needs no data: it does not read or write the tables. Rollback past it runs the down migration, after which the older version can insert a shipment at a hand-over.
- The rows of the two tables are lost; agora has no production and no real data.

## Data classification

No new data. The dropped rows hold no personal data.

## Threat model

- No new surface. The down file creates the tables as the owner role, so the login of the service gets the same rights as before and no more.

## Impact

`contexts/ordering/migrations/order`, `order` tests and README, `contracts/buf.yaml`.
