## Why

Each step from an order to the seller's balance is safe on its own (outbox, idempotent consumers, database checks), but nothing compares the results. A parked event or a bug stays unseen until somebody complains.

## What Changes

- `payment` compares orders, payments, refunds, ledger entries and payouts every night at 02:30 Vietnam time, by the seven rules in the spec.
- `order` answers `ListOrderMoney` for that job, without buyer and address.
- A difference is kept in `reconciliation_items`. It counts as open when two runs at least 15 minutes apart saw it, and it is closed when a later run no longer sees it.
- `server reconcile -from <day> -to <day>` runs the same check over any period, for use after a restore.
- Two gauges, two alert rules and a runbook page.
- The job itself (schedule, lock, two-run rule, gauges, command) is the shared package `packages/go/pkg/reconcile`, because `order` needs the same for stock.

## Capabilities

### New Capabilities
- `money-reconciliation`: the rules, the job, the command and the alerts.

### Modified Capabilities

None.

## Impact

`contracts/platform/order/v1`, `order` (one read RPC, migration `0008_reconciliation`), `payment` (migration `0007_reconciliation`, scope `order.internal.read` on its order client), `packages/go/pkg/reconcile`, `infra/observability/prometheus/rules`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks`.

## Non-goals

- Repairing. An automatic repair of money hides the bug that caused it.
- The list of the payment provider (K5). It adds its rules to the same table later.
- The cash of a cash-on-delivery order. It never passes through the system; only the platform share is compared.
- An admin screen.

## Decisions

- Each service asks the other through a call. The warehouse receives the same events and would miss the same ones.
- `ListOrderMoney` also takes order ids. A payment that settled for an order that never moved is not in the changed orders, and open items have to be looked at again.
- Money and xu are compared separately: an order paid with nothing but xu has a payment of 0 with the xu of the order.
- The commission is recomputed with the rate stored in its entry, because the configured rate can change. A missing commission entry is not reported: it is written in one transaction with the credit, and a rate of 0 writes none.
- A payment that was refunded in full may have no credit: a refund that lands before `OrderPaid` of a cancelled order leaves nothing to credit.
- The rules follow `paid_at` of the order, as the platform share does, and not the payment method: a buyer can pay a cash order online, and a seller can hand over an unpaid one.
- A return changes no row of its order, so the changed orders include those with a changed return.
- A return is compared by the existence of its refund, not by the amount: `payment` caps a return at what is left of the payment.
- The second run starts by itself 15 minutes after a first sighting, so a difference is confirmed in the same night.

## Non-functional requirements

- Performance: pages of 500 orders and 200 ids, indexes on `updated_at` in both databases; one replica runs, under an advisory lock.
- Availability: a run that cannot reach `order` fails as a whole, changes no item and is tried again after 5 minutes.
- Compatibility: additive contract.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `reconciliation_items.subject_id`, `ours`, `theirs` | `payment_db` | internal: ids of orders, payments, refunds and payouts with amounts, no user id | find a difference | kept, closed items stay as history |

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of all orders | Information disclosure through `ListOrderMoney` | service principal with `order.internal.read` only, no gateway route, no buyer and no address |
| Trust in the check | Repudiation: a broken job looks like a clean one | alert when no run succeeded for 26 hours |
