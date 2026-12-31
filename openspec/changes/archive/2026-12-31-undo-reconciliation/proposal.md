## Why

`undo-answers` lets nothing write the old tables of refunds and of the wallet any more, and removes the functions with which the nightly comparison reads them. The comparison also cannot see a cancel, or an undo that was never booked. This change moves it to the new books first, so that the writers can follow.
It is part of step M4 of `plans/money-flows/plan.md` (sections 5, 8 and 11).

## What Changes

- The nightly run compares every undo of `order` with its booking, its transfer and its batch, checks that every batch sums to 0, that an order that was undone as a whole leaves the seller nothing, and that both services released the same orders.
- The rules `return_refund` and `refund_entry` go. `cod_share` keeps the sale only.
- The runbook says for each rule who is wrong and what to do, also for a release that `payment` never got.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `money-reconciliation`: the rules on the new books.

## Impact

`contexts/payment/payment/internal/{reconcile,store/reconcile.go}`, `store/{reconcile_snapshot,undo_agreement}_test.go`, `docs/runbooks/reconciliation.md`. No migration, no contract, no setting.

## Non-goals

- Writing the new books (`undo-answers`, `balanced-ledger`), and `order` listing its undos (`order-reads-answers`). Until then the tests give the comparison an `OrderMoney` of their own.
- Dropping the old tables, and closing the open items of the rules that go (`old-books-removal`).
- Comparing the xu with `promotion` and the stock with `listing`: both need a new read in another service. The xu that wait have the alert `XuReturnOwed`. Open point of the step, for M5.
- A repair of a wrong wallet. `wallet_adjustments` comes with M8; until then the item stays open, and the runbook says so.
- An automatic repeat of `OrderReturnsClosed`.

## Non-functional requirements

- The run stays read-only except for its own two tables, and needs row rights only.
- 100000 orders of a period are compared in pages of 200, each with a fixed number of queries.

## Data classification

personal data: none is added. An item names ids of orders, undos and payouts, and amounts.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Books | Repudiation: a wrong booking agrees with itself, because `payment` copies the parts of the event | The parts are compared with the row in `order`, the commission is computed again from the sale, and the whole order is checked by its sum |
| Seller's money | Denial of service: a release that got lost holds it and nobody knows | `released_order` names the order after one night, the runbook the way to send it again |
| Comparison | Tampering: a rule never fires, because its test made books that the service would not write | The random series of `undo-answers` runs the comparison on books of the service |

## Rollout and rollback

One release with the whole step; on its own it would report every order. No way back (owner, 2026-12-31); faults are fixed forward in `dev`.
