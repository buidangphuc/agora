## Why

The wallet of a seller is one list of rows with ten types. What Agora earned, paid and holds has no row, so it cannot be added up or checked. The money that is held is found by a list of types in SQL: a new type could be withdrawn on the day it is added.
This change lets the wallet read and write the balanced ledger of `payment-answers-contract` (step M4 of `plans/money-flows/plan.md`, decision D8, findings 1, 3 and 4 of section 12).

## What Changes

- Balance, held money, payouts, plan fees and the list of a wallet come from `ledger_batches` and `ledger_entries`.
- Money is held per order: the sum of the seller's entries of each order that is not released, never below 0. No type is named.
- A payout and its return are two batches. The status of a payout line comes from the payout.
- `ListLedgerEntries` shows the same lines as today, built from the other side of each batch. A new line "Agora bù khoản hoàn" shows a compensation. The reference of a sale is the order, no longer the payment.
- `GetOrderSettlement` answers from the batches of an order and names the compensation. The seller's card shows it together with the voucher part taken back, so that its rows add up to the net.
- The figure of xu income reads the new tables. Its value does not change.
- No SQL of the wallet names a status or a type by hand, and the ban check compares the enum.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-payout-holdback`: held money by order, payouts as batches.
- `balanced-ledger`: how the wallet is read from the batches.
- `seller-commission`: the settlement of an order with its compensation.
- `seller-fee-charge`, `seller-settlement-credit`, `seller-refund-deduction`: the rules of rows by type go; the balanced ledger has its own.
- `typed-app-values`: `payment` compares codes and not words.
- `ui-seller`: the label and the two rows of the card.

## Impact

`contexts/payment/payment/internal`: `store/{ledger,holdback,wallet,wallet_debt,payout_tx,obligations,xu_income,order_settlement,account_status}.go`, `store/fake/{ledger,payout_tx,wallet,account_status}.go`, `payment/{wallet_ledger,seller_fee,payout,payout_queue,obligations}.go`,
`rpc/{wallet_ledger,order_settlement,seller_fee,payout*}.go`, `events/account_status.go`; `apps/seller` (settlement card), `apps/admin` (settlement rows of the payment page). No migration, no topic, no setting.

## Non-goals

- Writing a sale, an undo or a compensation (`undo-answers`).
- Dropping `wallet_ledger` and `payout_requests.ledger_entry_id` (`old-books-removal`), and the rule `payout_entry` of the reconciliation (`undo-reconciliation`).
- `GetOrderStatement`, cash orders in the settlement view, payout states with a bank reference, adjustments, debts (M8); `cash_debts` in the held money (M7).
- A flag for an erased payout account (finding 2, M8).

## Non-functional requirements

- Balance and hold of a seller are one query, also for the 100 sellers of a page of the payout queue. With 20000 orders of one seller it takes less than 50 ms at p95 on the local database.
- Every write that reads or changes a balance takes the seller lock, as today.
- What a seller sees in his wallet for a sale, a refund, a fee and a payout keeps its lines, words, amounts and order.

## Data classification

personal data: ids of sellers and orders, as today. Bank details stay in `payout_requests`.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Held money | Elevation of privilege: a new kind of entry can be withdrawn before the order is released | Held is every entry with an order that is not released; `TestAnyKindOfEntryOfAnOpenOrderIsHeld` walks all kinds |
| Held money | Tampering: the debt of one order frees the held money of another | The floor of 0 is taken per order, before the sum |
| Wallet of another seller | Information disclosure | The list reads by `ledger_batches.seller_id` from the principal, as today |
| Balance | Tampering: a fee and a payout at once overdraw | The seller lock and the check in the transaction of the batch |

## Rollout and rollback

One release with the whole step; not usable without `undo-answers`, which writes the sales. The data of `payment` and `order` is reset together with it, on the owner's word: the old rows are not copied. No way back (owner, 2026-12-31); faults are fixed forward in `dev`.
