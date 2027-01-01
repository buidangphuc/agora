# ADR-0029 — `order` decides every undo of a sale, `payment` executes it

**Status:** Accepted by the owner · **Date:** 2026-12-31 · **Amends:** ADR-0009 · **Relates to:** ADR-0007, ADR-0024, ADR-0025, ADR-0026, ADR-0028 (draft)

## Context

A sale is taken back by a cancel, a return, a direct refund, a ruling or, soon, a lost parcel. Cancels and returns are decided in `order`, direct refunds in `payment`, COD returns are computed in `order`
and online returns in `payment`. Each side keeps its own limit. People are told "refunded" when `order` changes a status, before `payment` booked anything and possibly with another amount.
The design is in [plans/money-flows/plan.md](../../plans/money-flows/plan.md).

## Decision

1. **Every undo is one row in `order`**, written under the lock of the order row, with amounts that never change. Its id is the refund key of today (`cancel:`, `return:`, `rpc:`).
2. **One package computes the parts.** `payment` checks and books them exactly, or refuses with a code. It never reduces an amount.
3. **`payment` answers every undo** with a versioned event: booked or refused, and later where the money is. Until it is booked, the seller's money of that order is not released. `order` keeps the answer and computes one stage that all screens and notices read.
4. **Direct refunds are decided in `order`.** `payment.RefundPayment` goes.
5. **The ledger is balanced:** every batch sums to 0, and Agora's own side has accounts. Money is held per order, not per type of entry. A ruling on COD cash holds the same amount in the seller's wallet.
6. **Disputes stay outside `order`** (ADR-0026, service `cases`). `order` keeps only a hold, written before the dispute is stored, and applies the ruling.
7. `payment` reads `UndoDecided` instead of the money meaning of `OrderCancelled`, and `notification` reads `payment.events` for payouts and balances. Both amend ADR-0009.

As built (point 2): a claim for goods names order lines and units. The value of each line is fixed at placement, and `order` computes an undo from these values. A claim without goods names an amount and no lines.

As built (stock): the undo of a return waits for the seller to say which units can be sold again. `order` then returns them through `ListingService.ReturnStock`, keyed by the undo id, and repeats the call until `listing` takes them (ADR-0008). A cancel releases its reservations as before.

As built (point 3): the stage is not stored. `order/internal/store/stage.go` gives it from the claim and the undo, the three events and the reads carry it, and `undo-progressed:<undo_id>:<version>` counts its changes.

As built (feedback): `order` tells the stage, and `notification` reads only `order.events` for undos. `ListOrderUndos` and the queues of staff are the only reads of the state of a refund; the older list of returns, the stored notice texts and the free words of `payment` are gone from the contract.

As built (seller's money): `payment` tells payouts, debts, corrections, released orders and money that fits no order with three events of its own on `payment.events`, and `notification` reads them in the group `notification.payment`. `order` ignores them. None of them is an undo, and none is stored in `order`.
As built (point 6): the hold of a dispute counts from its opening, and the stage IN_DISPUTE from the moment `DisputeChanged` confirms it. `notification` does not read `DisputeChanged`: `order` tells the stage. `DisputeResolved`, `OrderReturn.can_escalate`, `CreateDisputeRequest.defendant_id` and the right of a service to read a return are gone.

## Transactions that change

| One transaction today | After | What replaces it |
|---|---|---|
| Direct refund in `payment`: limit, refund row, transfer, wallet, event | Decision in `order`; booking stays one transaction in `payment` | Outbox and undo id. The value is taken in `order` at once. No answer in 10 minutes: repeated, then daily until the money arrived. Alert after 15 minutes, nightly rule |
| `PaymentRefunded` with the refund, from which `promotion` returns xu | `order` marks xu as owed with the undo and calls `ReturnXu` | Mark, sweep, same key. Xu may come back before the money |
| Return closed, parts and share reversal in `order` | Return closed, undo and one event | Same transaction |
| Ruling: approve, then refund, two transactions | One | – |

**Kept whole:** status of the order, claim, undo, sold count and outbox; payment row, undo, transfer request, ledger batch and outbox; receipt before settlement; payout state, its entries, the debt of the seller and its event; a correction, its entries and the debt.

## While something is down

`payment` down: cancels, claims and rulings work, money follows. `order` down: nobody can start a refund, staff included; today staff can. Payouts and stuck transfers do not need `order`. Browsing, checkout and paying use none of this.

## Alternatives

- **`payment` decides everything.** Strongest for the books. Rejected: it needs copies of lines, open claims, fault and voucher policy, and the limit of a claim would leave the order lock.
- **A service for after-sale cases that also decides money.** Rejected now: cancel with undo, limit with claim and release with "nothing open" would be cut, and each replacement is a copy of the claim in `order`.
- **Only correct the messages.** Cheapest. Rejected: two limits, two COD processes and rulings without effect stay.

## Consequences

- One place to add the next way of taking back a sale, and one event pair for it.
- `order` grows. When somebody else answers for refunds, the undo can move: its id does not depend on the service. The cut would then be "order cancelled + undo written".
- Specs with fixed amounts change by some VND, because one rounding rule replaces two and commission follows goods only.
