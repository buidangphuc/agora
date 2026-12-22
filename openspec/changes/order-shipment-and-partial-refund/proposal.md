## Why

The seller app ships orders only through `UpdateOrderStatus`, which wrote no shipment, so every tracking lookup for
those orders found nothing. `CreateShipment` made up a tracking number when the seller gave none. And any refunded
return, however small, removed all units of the order from the listings' sold count.

## What Changes

- `UpdateOrderStatus` to Shipped goes through the same transaction as `CreateShipment` and creates the shipment with the
  optional tracking number and no carrier, because the seller app never asks for one. `CreateShipment` keeps its default.
- The tracking code is optional (migration 0032 makes `shipments.tracking_code` nullable) and unique only when present.
  No number is invented. A number already in use is `ALREADY_EXISTS`; the bulk ship result explains it on its row.
- The sold count is reversed once the refunded returns of an order reach its total without shipping, summed under the
  order row lock.
- No proto change, no new RPC, no new configuration.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-lifecycle-guards`: shipping by status change creates the shipment; the tracking code is optional.
- `seller-bulk-ship`: a duplicate tracking number fails its own row with a reason.
- `order-listing-sales`: a partial refund leaves the sold count.

## Impact

- `team-order`: `internal/order`, `internal/store` and its fake, one migration, README, FEATURES.yaml.
- `team-frontend-seller`: one more reason text in the bulk ship result, FEATURES.yaml.
- A seller can no longer give two orders the same tracking number from the order screen.
- `platform-e2e`: no step asserted the old behaviour.

## Non-goals

Backfilling shipments for orders already shipped; correcting sold counts already reversed by a partial refund; choosing
a carrier in the seller app.

## Non-functional requirements

- Status, shipment, checkpoint and `OrderShipped` still commit in one transaction.
- Refunds of one order are serialised by its row lock; the lock is taken before the return row, in the same order as
  creating and re-approving a return.

## Rollout and rollback

- Code older than migration 0032 cannot read a shipment without a tracking code: `GetShipmentTracking` and
  `UpdateShipmentStatus` return `INTERNAL` for it. Old replicas hit this for new rows during a rolling deploy.
- Reverting the code therefore also needs migration 0032 down, or at least its `UPDATE` that fills the NULL codes, run
  once no new replica is left. Leaving the data as it is breaks tracking for those orders.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| tracking code, carrier | `shipments` (team-order) | business record linked to an order | delivery tracking | unchanged |

No new field is collected, logged or sent.

## Threat model

- Asset: tracking data and the public sold count.
- Abuse: probing whether a tracking code exists. The caller must own a shippable order, and the error names no code or order.
- Abuse: lowering a listing's sold count with a token refund. A partial refund no longer changes it.
- Authorization is unchanged: seller of the order or admin.
