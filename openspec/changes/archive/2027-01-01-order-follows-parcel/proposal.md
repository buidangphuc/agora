## Why

An order completed and could be returned or refunded while its parcel was still on the road, and a parcel that never arrived left the order open for ever.

## What Changes

- The auto-complete window counts from the delivery. Receipt, returns and cash goodwill need a delivery.
- The seller and staff no longer complete an order.
- A parcel that fails cancels the order through the one cancel, as DELIVERY. Lost and damaged goods are written off and borne by Agora.
- A cancel closes the open return claims.
- Staff can force cancel a hand-over older than 14 days without a delivery.

## Capabilities

### Modified Capabilities
- `order-lifecycle-guards`: the table, the cancel, the failed delivery, lost goods, COD vouchers.
- `order-receipt-completion`: receipt, window, facts, returns.
- `order-lifecycle-contract`: the precondition of the receipt.
- `goodwill-refunds`: cash orders.
- `undo-record`: claims of a cancelled order.
- `order-read-access`: the force cancel.
- `order-admin-audit`: the refused completion.

## Impact

`contexts/ordering/order`; a test of `contexts/payment/payment`.

## Non-goals

- Hearing the parcel events (change `order-hears-parcel`).
- Asking `logistics` for the state of a parcel.

## Non-functional requirements

- Every new rule is part of the compare-and-set or runs under the row lock of the order.
- No migration and no contract change.

## Data classification

No new personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of a seller | Tampering: a completion or a return before the goods arrive | `delivered_at` is checked in the write |
| Money of Agora | Elevation of privilege: a cancel borne by Agora for an unpaid order | Only LOST and DAMAGED, only from SHIPPED |
| Order on the road | Tampering: staff cancel a parcel that is under way | 14 days without a delivery, `order.force_cancel`, audit first |
| Action of staff | Repudiation | The audit row is written before the cancel |

## Rollout and rollback

`payment` knows `UNDO_ACTOR_DELIVERY` before `order` is released. Agora has no production data. Rollback is the previous version.
