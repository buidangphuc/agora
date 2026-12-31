## Why

`order` announces a refund and forgets it. It does not know whether `payment` booked it, whether the money arrived or got stuck, and it releases the seller's money of an order whose refund was never taken from him. A cancelled order is never released at all, so a compensation on it would be held for ever.
This is the half of step M4 of `plans/money-flows/plan.md` that belongs to `order`: sections 6.2, 6.4, 6.5, 8 and 11.

## What Changes

- `order` reads `UndoMoneyChanged` and keeps on each undo whether it is booked, where the money is, what the seller got or gave, and the version of the answer.
- It asks again with `UndoMoneyRepeated`: after 10 minutes without an answer and then every hour, and every 24 hours while money is on its way or stuck. When the seller paid cash for a refund that Agora bears, it asks until `payment` says that it knows.
- `RetryUndoBooking` lets staff with `refund.decide` ask again, audited first.
- The seller's money of an order is released only when every undo of it is booked. A cancelled order is released as soon as that is true, whatever its status was before.
- A cancelled order takes no more returns: refunding, approving, both sweeps and a ruling refuse or skip it.
- Staff choose who bears a goodwill refund, the seller or Agora, each time. A cancel can carry a bearer too, for the delivery cancel of logistics.
- An account is not deleted while an undo of the user is not booked, or while money to him as a buyer is on its way or stuck.
- Alerts: an undo without an answer for 15 minutes, a refused one, a stuck transfer, one on its way for more than 3 days, and a failed transfer of money that fits no order.

## Capabilities

### New Capabilities
- `undo-follow-up`: how `order` follows an undo until it is booked and the money arrived.

### Modified Capabilities
- `undo-record`: booking state and bearer of a new undo, decisions on a cancelled order.
- `goodwill-refunds`, `undo-contract`, `admin-finance-lookup-ui`: the choice of the bearer.
- `order-receipt-completion`, `cash-refund-claims`: when the money of an order is released.
- `order-dispute-refund`, `return-refund-settlement`: a cancelled order.
- `order-user-obligations`, `identity-account-deletion`: open refunds.
- `order-service-runtime`: the second event of the payment consumer.
- `money-reconciliation`: `ListOrderMoney` names every undo and the release of an order, and both bring the order into the period.

## Impact

`contexts/ordering/order`, `contexts/ordering/migrations/order/0009_undo_answers`, `edge/gateway` (one route), `contexts/identity/identity` (one blocker), `packages/go/pkg/auditx`, `contracts/testdata/{refusal-reasons,audit-catalogue}.json`, `contracts/event_types_contract_test.go`, `apps/admin`, `apps/buyer`,
`infra/observability/prometheus/rules/alerts.yml`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/alerts.md`. No new topic, consumer group or setting. No new call between services.

## Non-goals

- Changing the amounts of an undo that `payment` refused because it is wrong itself. The design says how such an undo is repaired; no command for it is built.
- Sending `OrderReturnsClosed` again by itself. The nightly comparison names a release that `payment` does not have, and its runbook the way to send it (`undo-reconciliation`).
- Stages, notices, `ListOrderUndos`, `QuoteUndo`, a queue or a button for refused undos (M5). Until then the alert and the runbook name the undo, and staff call the RPC.
- The cancel by delivery itself, its actor, its transition from SHIPPED and closing the open return of a cancelled order: logistics, after this step.
- Dispute holds and the hold for cash of a ruling (M7).
- Removing `refunded_returns` and `valued_returns` of `OrderMoney` (`old-books-removal`).

## Non-functional requirements

- An answer is applied in one statement on one row. It never changes `orders.updated_at`, on which the sweeps of stock, vouchers and flash units depend.
- Two replicas send one question.
- The sweep reads the orders to release and the undos to ask about through partial indexes, also with 100000 closed orders, and so does the gauge.
- With `payment` down, cancels, returns, rulings and goodwill refunds work as before; only the release and the deletion of an account wait.

## Data classification

personal data: the stored body of an undo holds the ids of buyer and seller, as its row and the outbox do. No contact data, no note. A refusal code is not personal.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's money | Denial of service: an answer that got lost holds it for ever | Repeats every hour, the alert after 15 minutes, `RetryUndoBooking` |
| Agora's money | Elevation of privilege: a seller names Agora as the bearer | `PERMISSION_DENIED` for a seller; staff need `payment.refund`, and the audit entry names the bearer before the refund |
| Agora's money | Tampering: an old answer comes after a newer one | Only a higher version is applied, in the WHERE of the UPDATE |
| Buyer's money | Elevation of privilege: a person asks for a booking to pay twice | `RetryUndoBooking` sends the stored body; `payment` books an id once. Permission `refund.decide`, audited, one attempt at the gateway |
| Ledger of a cancelled order | Tampering: a return of it is refunded a second time | The status is checked under the lock of the order row |

## Rollout and rollback

One release with the whole step. `payment` starts first: `order` would otherwise wait for answers that nobody gives; the first repeat after 10 minutes heals that case. The data of `order_db` and `payment_db` is reset together, on the owner's word. An undo from before the migration has no stored body and is never asked about.
Logistics may start its order step after this one; its migration is 0010 or later. No way back (owner, 2026-12-31).
