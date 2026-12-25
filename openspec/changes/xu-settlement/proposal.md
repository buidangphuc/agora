## Why

An order can cost 0 dong, because xu (change `checkout-xu-hold`) or a platform voucher cover it. Such an order has nothing to pay, but it
waits for a payment, and its seller is never credited: the settlement refuses an amount of 0 and sends the event to the dead-letter topic.
An order with xu also loses its price breakdown, so its seller gets neither the xu part nor a correct commission.

## What Changes

- `PAYMENT_METHOD_NOT_NEEDED`: `order` gives it to every placed order with a total of 0, whatever the buyer chose. A client that sends it is
  refused. Method and payment deadline are decided per order, no longer per checkout.
- `payment` settles such an order from its `OrderPlaced` event: one PAID payment of 0 and its `PaymentSettled` row in one transaction.
  `StartPayment` and `CreatePayment` refuse it. The branch of `StartPayment` that settled a total of 0 is deleted.
- `payment_transactions.xu_amount` is copied from the order. The credit of a seller is money + xu + platform voucher share. A credit of 0
  writes no entry and is no error. The commission base does not change.
- The cancel of a paid order of 0 dong writes one refund of 0, sets the payment to `REFUNDED`, and takes back the whole credit and the whole
  commission.
- `OrderPaidEvent.xu_amount`; the breakdown check of the event includes xu. `GetOrderSettlement` shows `xu_credited`.
- The seller sees the order value (money + xu) in the notification and the tables, and both parts on the order page. A reminder never asks
  for 0 dong.

## Capabilities

### New Capabilities
- `xu-settlement`: an order of 0 dong completes, and the seller of an order with xu is paid in full.

### Modified Capabilities
- `seller-settlement-credit`: the credit includes the xu of the payment; `OrderPlaced` is no longer ignored.
- `order-paid-price-breakdown`: the sum check includes xu.
- `order-unpaid-expiry`: an order of 0 dong is not reminded.
- `notification-order-work`: a new order names its value.
- `payment-service-runtime`: the settlement consumer handles `OrderPlaced`.

## Impact

`contracts/platform/{payment,order}/v1` (additive), `contexts/payment/payment` (migration `0006`), `contexts/ordering/order`,
`contexts/messaging/notification`, `packages/web/contract`, `apps/seller`, `apps/buyer`, `e2e`. No setting, no new topic, no new consumer
group and no new pair of calling services.

## Non-goals

- A refund gives no xu back to the buyer yet, and the xu part of the seller's deduction is booked under the voucher type. The change
  `xu-refunds` closes both; the net amount of the seller is right already.
- The seller of a cash-on-delivery order is still short by the xu and the voucher share (change `cod-platform-share`).
- No screen sends xu yet.

## Non-functional requirements

- A redelivered or repeated event changes nothing. The credit and the cancel give the same result in either order.
- The payment and its `PaymentSettled` row are written in one transaction.

## Data classification

personal data: the payment row holds the buyer id and gains an xu amount. Retention and erasure of the row do not change. Logs carry order
and payment ids, never a user id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Order | Elevation of privilege: a client asks for an order that needs no payment | `CreateOrder` refuses the method; only a total of 0 sets it |
| Seller wallet | Tampering: a repeated event credits twice | One payment per order; unique (type, reference) in the ledger |
| Platform money | Tampering: a seller keeps the credit of a cancelled free order | The cancel reverses the whole credit, before or after it is booked |

## Rollout and rollback

`payment` first, then `order`, then the apps. Nothing is in production: the rollback is the previous version.
