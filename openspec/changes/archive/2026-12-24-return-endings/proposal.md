## Why

An approved return can stay open for ever. When the order was paid online, only the seller or an admin refunds it, so a
silent seller keeps the buyer's money. When the order was cash on delivery, the return has no end at all: it must stay
APPROVED, and it blocks the account deletion of the buyer and of the seller.

## What Changes

- An APPROVED return of an online-paid order carries a stored deadline, `auto_refund_at`, 3 days after the approval
  (`RETURN_AUTO_REFUND_AFTER`, default 72h). The lifecycle sweep refunds it as the system when nobody answered. It uses the
  write of a seller refund, so the fact, the sales count and the one-refund guarantee are the same.
- An APPROVED cash-on-delivery return can be closed by the seller or an admin as `SETTLED_OUTSIDE`. This records a refund
  made outside the system: no event and no money entry.
- The store refuses a refund of an order never paid online and an outside settlement of an order paid online, under the
  order row lock.
- `SETTLED_OUTSIDE` counts like `REFUNDED` for the sold count, is closed for account deletion and for disputes. An APPROVED
  cash-on-delivery return no longer counts as an obligation of the buyer.
- The seller and buyer screens show the refund date and the new status.
- Contract: `RETURN_STATUS_SETTLED_OUTSIDE = 5`, `OrderReturn.auto_refund_at = 11`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `return-refund-settlement`: the system refund, the outside settlement, and the paid check in the store.
- `order-receipt-completion`: one more lifecycle duration; the auto-approve pass is separate from the refund pass.
- `order-user-obligations`: which returns count for which party.
- `order-listing-sales`: outside settlements reverse or prevent the count.
- `order-dispute-refund`: a return settled outside is closed.
- `seller-return-refund-ui`, `ui-orders`: the date, the new action and the new label.

## Impact

- `contracts`, `order` (one migration, one setting), `buyer`, `seller`, `packages/web/contract`, the e2e overlay.
- `payment` and `notification` are unchanged: they already consume `ReturnRefunded`.

## Non-goals

A buyer's objection to an outside settlement and its admin review; the debt of a seller whose ledger goes negative; a
reversal of the seller's right to reject an approved return before the deadline.

## Non-functional requirements

- One refund per return: the status compare-and-set, the outbox row and the sales reversal commit in one transaction.
- The refund pass handles at most 100 returns per run and reads them through a partial index on APPROVED returns.
- The order row is locked before the return row, in the same order as creating and re-approving a return.
- A lost race is skipped and never fails the sweep; a failure of one return does not stop the others.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `auto_refund_at` | `order_returns` (`order`) | business record linked to an order | refund deadline | as the return |
| status `SETTLED_OUTSIDE` | `order_returns` (`order`) | business record linked to an order | end of a cash return | as the return |

No personal data is added. The refund pass logs the return id only.

## Threat model

- Asset: the buyer's money and the seller's ledger.
- Abuse: two refunds of one return through concurrent sweeps, seller calls or rulings. One compare-and-set wins, and
  `payment` applies one refund id per return.
- Abuse: a refund of money the platform never held. The store checks the paid time under the order row lock.
- Abuse: a seller closes an online-paid return as settled outside to avoid the refund. The store and the service refuse it.
- Abuse: a seller claims an outside refund that was never paid. The claim is recorded and shown to the buyer; the objection
  is a later change.
- Residual risk: a seller who also calls `RefundPayment` by hand for the same return pays twice for a partial return, up to
  what the buyer paid. No screen makes that call.

## Rollout and rollback

- `0002` adds a nullable column and an index. Returns approved before it have no deadline and stay with the seller.
- Rolling back needs no data change for `auto_refund_at`. Older code shows `SETTLED_OUTSIDE` returns as an unknown status.
