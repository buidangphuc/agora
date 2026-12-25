## Why

An order can be paid with money, with xu or with both (`checkout-xu-hold`, `xu-settlement`). A refund of such an order only knows money:
a cancelled or returned order gives no xu back, an order of 0 dong cannot be returned, and a full direct refund stops at the money.

## What Changes

- A refund amount means order value (money + xu). Each refund returns both parts in the proportion used: after a total refunded value T the
  buyer has `floor(xu * T / value)` xu back and the rest in money. The last refund closes both parts.
- `payment` makes the split under the payment row lock, stores it (`payment_refunds.xu_amount`, `payment_transactions.refunded_xu`) and
  announces it in `PaymentRefunded.xu_amount`. A refund of xu alone is announced too. The provider is asked for the money only.
- The seller gives back the money as `REFUND_DEDUCTION` and the xu as the new entry type `XU_CLAWBACK`. The commission and the platform
  voucher share go back in the proportion of the refunded value.
- `promotion` reads `payment.events` (new group `promotion.payment`) and returns the xu once per refund, never more than the order still holds.
- `order` counts in order value: the cap of a return, the goods amount, the direct refunds and the sold count.
- The buyer's messages name the xu account, and the order page shows both parts of every refund.

## Capabilities

### New Capabilities
- `xu-refunds`: a refund of an order paid in the system gives back money as money and xu as xu.

## Impact

`contracts/platform/{payment,order}/v1` (additive), `packages/go/pkg/refundsplit`, `contexts/payment/payment` (migration `0007`),
`contexts/ordering/order`, `contexts/growth/promotion` (migration `0011`), `contexts/messaging/notification`, `infra/compose/topics.txt`,
`infra/gitops/platform/infra/redpanda.yaml`, `docs/architecture`, `packages/web/contract`, `apps/buyer`, `apps/seller`, `e2e`. New topic
`payment.events.promotion.dlq`. No new setting and no new pair of calling services.

## Non-goals

- Cash on delivery (`cod-platform-share`): such an order has no payment, so nothing here gives its xu back.
- The buyer's checkout, and naming both parts before a cancel (`checkout-xu-ui`).

## Non-functional requirements

- A redelivered or repeated refund changes nothing. The credit of the seller and a refund give the same result in either order.
- A payment without xu keeps every amount it had before this change.
- The xu follow the money within seconds while Kafka runs; if `promotion` is down they follow when it is back.

## Data classification

personal data: none new. `PaymentRefunded` and `xu_returns` carry order ids, refund keys and amounts, no user id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Xu account | Tampering: one order gives its xu back twice, by a release and a refund | Both take from the same hold under its lock; one row per refund key |
| Platform money | Tampering: xu come back as money | The split is made by `payment` from the stored parts; a request names a value only |
| Seller wallet | Tampering: a redelivered event deducts twice | Unique (type, reference) in the ledger, reference = refund key |

## Rollout and rollback

`payment` and `promotion` first, then `order`, then the apps. Nothing is in production: the rollback is the previous version.
