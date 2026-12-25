## Why

A shop voucher and a platform voucher can each be as large as the subtotal of a shop. `quoteCheckout` then sets the negative total of
the order to 0 but keeps the full platform share. The stored numbers do not add up, `OrderPaidEvent` loses its price breakdown, and the
settlement of the seller has no commission base.

## What Changes

- The platform share of an order is at most what the order still costs: items + shipping fee - shop discount. The part of the voucher
  that does not fit is lost, as it is today. The amount the buyer pays does not change.
- The preview without an address caps the share again with a shipping fee of 0.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-multishop-checkout`: the platform share is capped, and the figures of every order add up.

## Impact

`contexts/ordering/order/internal/order` (quote and preview). No contract, no migration, no setting. Stored orders are not changed.

## Non-goals

- The lost part does not move to another shop: that would lower what the buyer pays.
- The rule of `promotion` stays: each voucher is checked against the subtotal alone.

## Non-functional requirements

None: one comparison per shop, no new call.

## Data classification

None: no data is collected, stored, logged or sent that was not before.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller credit | Tampering: a voucher pair makes the platform share larger than the order | The share is capped in the one quote function that preview and checkout use |

## Rollout and rollback

A normal release of `order`. The rollback is the previous version.
