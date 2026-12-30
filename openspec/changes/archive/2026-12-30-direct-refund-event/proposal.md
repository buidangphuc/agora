## Why

A refund made with `RefundPayment`, outside a return or a cancel, stays inside `payment`. The order does not show it, the seller's revenue
keeps the full sale, the buyer hears nothing, and a later return can still ask for the money that was already paid back.

## What Changes

- `payment` announces every applied refund as `PaymentRefunded` on `payment.events`, in the transaction of the refund.
- `order` records the refunds of a seller or an admin on the order, once per refund, and announces them as `OrderRefundRecorded` on
  `order.events`. It ignores the refunds of returns and cancels, which it started itself.
- A new return can ask only for what returns and direct refunds left. Refunded goods leave the sold count, whichever way they were refunded.
- `analytics` lowers the revenue by the refund. A cancel after a direct refund reverses only the rest of the sale.
- The buyer gets one notification with the amount. The seller's order detail shows the refund.

## Capabilities

### New Capabilities
- `order-direct-refunds`: what `order` records, announces and shows of a refund that it did not start.

### Modified Capabilities
- `payment-cumulative-refunds`: the fact `PaymentRefunded`.
- `return-refund-settlement`: the returnable remainder.
- `order-facts`: the correction for a direct refund and the cancel after one.
- `notification-order-work`: the message to the buyer.

## Impact

`contracts/platform/{payment,order}/v1` (additive), `contexts/payment/payment`, `contexts/ordering/order` (migration
`0007_direct_refunds`), `contexts/analytics/analytics`, `contexts/messaging/notification`, `packages/web/contract`, `apps/seller`,
ADR-0009.

## Decisions

- The owner keeps `RefundPayment` without a button (2026-12-24).
- Only `order` reads `PaymentRefunded`: it knows the lines of the order, so `analytics` and `notification` keep one source, `order.events`.
- `PaymentRefunded` is written for every source with an applied amount above 0, for a later finance report.
- `refund_amount` of `OrderRefundRecorded` is money. Xu gets a field of its own later, so the text can name both.
- A refund of a cancelled order, or of an order that was never recorded as paid, is recorded and announced with `no_sale`: the buyer is told and no figure changes.

## Non-goals

- A full direct refund does not cancel the order. The seller's order detail warns before shipping.
- No screen for `RefundPayment`, and no list filter for refunded orders.
- A return that was approved before the direct refund keeps its amount; `payment` pays only what is left, as today.

## Non-functional requirements

- Order: the outbox publishes the rows of one order in the order they were written (`packages/go/pkg/outbox`), so `PaymentSettled` comes before `PaymentRefunded`.
- Concurrency: the order row lock serialises direct refunds, returns and cancels of one order.
- Delivery is at least once; a redelivered refund changes nothing.

## Data classification

`PaymentRefunded` carries ids, amounts and a time, and no buyer id. `OrderRefundRecorded` carries the buyer id, like `ReturnRefunded`:
pseudonymous. The free text reason of a refund is in neither event. The new table holds the refund key, the order id, an amount and a time.

## Threat model

- Tampering: the amount comes from the refund row that `payment` applied, never from a caller of `order`.
- Repudiation: an admin refund stays audited in `payment` before it is applied.
- Information disclosure: only the buyer of the order is notified.

## Rollout and rollback

Migration, `order`, `analytics` and `notification`, then `payment`, then the seller app. Each consumer ignores a type it does not know, so
the previous version of any service keeps running.
