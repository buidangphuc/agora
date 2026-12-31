## Why

After `goodwill-refund` and `undo-readers` every decision to give something back is made in `order` and read from `UndoDecided`, `ReturnChanged`, `UndoProgressed` and `OrderReturnsClosed`. The older way still stands beside it: `payment.RefundPayment`, the event
`PaymentRefunded` with a consumer in `promotion`, and four events of `order` that repeat a decision. Left in place, each is a second door to the same money. This is the last part of step M3 of `plans/money-flows/plan.md`.

## What Changes

- **BREAKING** (contract, no production): `PaymentService.RefundPayment` and `PaymentRefunded` go; `ReturnRefunded`, `ReturnRequested`, `ReturnSettledOutside`, `CodPlatformShareReversed` and `OrderRefundRecorded` go; `OrderCancelled` loses `goods_amount` and `refunded_amount`.
- `payment` books undos from `UndoDecided` only. `OrderCancelled` stays the fact about the order and moves no money.
- `payment` decides no refund any more, except that money which settles after an unpaid cancel goes back in full.
- `promotion` no longer reads `payment.events`; its consumer group and dead-letter topic go.
- `DisputeResolved` stays until M7.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `payment-cumulative-refunds`, `payment-service-runtime`, `undo-booking`, `seller-commission`, `seller-refund-deduction`, `seller-settlement-credit`, `unpaid-order-payment`, `cod-platform-share`: one source of refunds.
- `undo-record`, `cash-refund-claims`, `return-refund-settlement`, `order-dispute-refund`, `order-service-runtime`, `order-admin-audit`, `order-receipt-completion`, `order-lifecycle-guards`, `order-facts`, `order-lifecycle-contract`: the events of a decision.
- `xu-refunds`, `audit-query-contract`, `seller-return-refund-ui`, `discovery-seo-contract`: texts that name what goes.

## Impact

`contracts/platform/{order,payment}/v1`, `contracts/buf.yaml`, `contracts/testdata`, `contexts/payment/payment`, `contexts/ordering/order`, `contexts/growth/promotion`, `edge/gateway`, `packages/go/pkg/auditx`, `infra/compose/topics.txt`,
`infra/gitops/platform/infra/redpanda.yaml`, `docs`, `e2e`. No migration.

## Non-goals

- `payment_refunds`, `cod_share_reversals` and the columns of the undo sums: `payment_undos` replaces them in M4. The source `LEGACY` goes with them.
- `DisputeResolved` (M7), `GetOrderSettlement` (M8), the target `order_id` of `ReleaseXu`.

## Non-functional requirements

- A search over `apps`, `contexts`, `edge`, `packages`, `e2e`, `infra` and `docs` finds no removed name outside of ADRs, plans and archived changes.
- `buf breaking` passes with named exceptions only, and every removed field number and name is reserved.
- No behaviour of a buyer, a seller or staff changes.

## Data classification

personal data: none is added. Three events that carry the ids of buyer and seller go.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of a payment | Elevation of privilege: the old RPC refunds beside the caps of `order` | The RPC and its forwarder are gone, so the gateway has no route for it |
| Money of an order | Denial of service: an undo that `payment` parks is no longer booked by an older event | The nightly rules `return_refund`, `payment_order` and `cod_share` with the alert `ReconciliationOpenItems`; no alert watches the dead-letter topic itself. M4 answers, repeats and holds the money |

## Rollout and rollback

The last pull request of the step, in one release with the others or after them, on drained topics or with the development data reset. Until M4 a parked `UndoDecided` has no second event behind it, and `OrderReturnsClosed` can release money of an order whose undo is
not booked. M4 should follow in the next release. Rollback is the version before this change, for all services together.
