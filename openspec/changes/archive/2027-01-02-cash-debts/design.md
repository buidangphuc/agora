## Context

Checked against `main` at `d87e2b595` on 2027-01-01. `P` = `contexts/payment/payment/internal`. The table `cash_debts`, the field `held_for_rulings`, the states and the messages are fixed in the design of `dispute-contract` ("Tables", "Transactions and locks"); this file says how `payment` builds them.

Today:

| Fact | Where |
|---|---|
| `UndoProgressed` is read only with CASH_DONE and CASH_CLOSED; SELLER_OWES_RULED is acknowledged and forgotten | `P/settlement/handler.go:196` |
| The stage of `UndoDecided` is not read, so a ruling that decides the refund looks like a seller who still owes by himself | `P/settlement/handler.go:172` |
| `storeCash` keeps only the two final states, once; `payment_undos.cash_state` has a CHECK on them | `P/store/undo_book.go:361`, migration `0007_books` |
| Held money is the money of orders that are not released | `P/store/ledger.go:176` |
| Cash of a cash order is in no ledger entry, so no present rule could hold it | `P/books/batches.go` |

## Files

One lane owns this change: `contexts/payment/**` and `docs/runbooks/reconciliation.md`.

| File | What | Also changed by M8 |
|---|---|---|
| `contexts/payment/migrations/payment/<next>_cash_debts.{up,down}.sql` | the table of the contract | M8 takes 0012 and 0013 in its own branch. The second to merge takes the next free number |
| `P/store/cash_debt.go` (new) | `SetCashDebt`, the two writes of `pgUndoTx`, `OrdersWithOpenDebt` | no |
| `P/store/undo_book.go` | two methods in `UndoTx`, one call in `MoveCashIn`, two in `BookUndoIn` | perhaps one call of its debt hook |
| `P/store/ledger.go` | `sellerFundsSQL`, `queryFunds` | other functions; by agreement never these two |
| `P/store/holdback.go` | `Withdrawal.HeldForRulings`, `HeldForRulingsOfBalance` | no |
| `P/store/fake/cash_debt.go` (new) | the twins of the two writes | no |
| `P/store/fake/{books,undo,ledger}.go` | the map of debts, its copy for a failed run, `fundsLocked` | all three; a few lines each here |
| `P/settlement/handler.go` | SELLER_OWES_RULED in both handlers | no |
| `P/rpc/wallet_ledger.go` | one field of the answer | one field of its own |
| `P/reconcile/cash_debt.go` (new) | the rule | no |
| `P/reconcile/money.go` | the rule in `Rules`, in the steps of `Money`, in `openItems`, in `compare` and in `compareOrder` | the rule `payout_entry` and its own rules |
| `P/store/reconcile.go` | `ReconciledUndo.CashDebt` and its join in `undosOf` | `PayoutErrors` |
| `P/store/schema_pg_test.go` | 19 tables in place of 18 | adds its own; the merge adds both |

`README.md` and `FEATURES.yaml` get their entries in one block. M6 changes nothing here.

## Table

The DDL is the one of the contract. Its rules, and why:

| Rule | Why |
|---|---|
| `undo_id` is the primary key and points to `payment_undos` | one debt per undo, whatever arrives how often; no debt without an undo that `payment` knows |
| `amount > 0`, `seller_id <> ''` | nothing to hold, or nobody to hold it from, is no debt |
| `closed_at`, and no delete | the closed row stops a late message from opening the debt again |
| index `(seller_id) INCLUDE (amount) WHERE closed_at IS NULL` | the funds of a seller read only his open debts |

`down` drops the table. `payment_undos.cash_state` stays as it is: it says how the cash ended, and the debt says that it waits by ruling.

## Writes

```go
// P/store/undo_book.go, in UndoTx
OpenCashDebt(r UndoRow, now time.Time) error
CloseCashDebt(undoID string, now time.Time) error

// P/store/cash_debt.go
func SetCashDebt(tx UndoTx, r UndoRow, state orderv1.UndoMoneyState, now time.Time) error
```

`r` is the row after `storeCash` and after `SaveUndo`, read under the order lock. `state` is what the message says.

| `r.CashState` | `state` | What `SetCashDebt` does |
|---|---|---|
| CASH_DONE or CASH_CLOSED | any | seller lock, `CloseCashDebt` |
| none | SELLER_OWES_RULED, seller known, money above 0 | seller lock, `OpenCashDebt` |
| none | everything else | nothing, no statement |

```sql
-- OpenCashDebt
INSERT INTO cash_debts (undo_id, order_id, seller_id, amount, opened_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (undo_id) DO UPDATE SET seller_id = EXCLUDED.seller_id, amount = EXCLUDED.amount
WHERE cash_debts.closed_at IS NULL AND (cash_debts.seller_id, cash_debts.amount) IS DISTINCT FROM (EXCLUDED.seller_id, EXCLUDED.amount)
-- CloseCashDebt
UPDATE cash_debts SET closed_at = $2 WHERE undo_id = $1 AND closed_at IS NULL
```

- The amount is `money` of the undo, the cash alone. Its xu and its voucher part left the wallet with the batch of the undo; holding the value would take them twice.
- The parts of a booked undo never change, so the update does nothing there. It is for an undo that `payment` refused and that came again with corrected parts under the same id (`TestACorrectedUndoIsBookedUnderItsId`). A correction to no cash or to no seller runs no statement and leaves the debt: closing it would stop a later correction from opening it again. The nightly rule reports it, and it is a fault that staff fix by hand.
- The function does not ask for the booking, the channel or the bearer. A seller who pays cash for a goodwill refund that Agora bears owes the buyer the cash too; he gets it back as `compensation_cash` with CASH_DONE, as today.

### Which message does what

| Message, row in `payment_undos` | Cash state kept | Debt |
|---|---|---|
| `UndoDecided`, stage SELLER_OWES_RULED, new or refused before | - | opens with the booking or the refusal |
| the same, booked already | - | opens when there is none; a closed one stays closed |
| `UndoDecided`, every other stage | - | - |
| `UndoProgressed`, money state SELLER_OWES_RULED | - | opens |
| `UndoProgressed` or `UndoMoneyRepeated` with CASH_DONE or CASH_CLOSED | the first one wins | closes |
| `UndoMoneyRepeated`, money state SELLER_OWES_RULED | - | opens |
| `UndoMoneyRepeated`, body with stage SELLER_OWES_RULED and another money state | by the money state | by the money state; the stage of the body is the one of the decision and is not read |
| `UndoProgressed`, stage IN_DISPUTE, money state SELLER_OWES or SELLER_SAYS_PAID | - | - |
| any `UndoProgressed` of an undo without a row | - | -; the question of `order` 10 minutes later brings it |

`handleUndoDecided` sets `UndoAsked.CashState` to SELLER_OWES_RULED when the stage is that, and leaves it empty otherwise. `handleUndoProgressed` also passes SELLER_OWES_RULED to `MoveUndoCash`. An unknown state is acknowledged, as today.
`MoveCashIn` returns early when nothing of the cash state changed; the call of `SetCashDebt` stands before that return, so that a repeated CASH_DONE still closes a debt.
No answer changes: `UndoMoneyChanged` does not name the debt, and a debt alone raises no version.

### What heals

| Lost | Healed by |
|---|---|
| the start, or the end, of a debt | the one question that `order` asks 10 minutes after a move into or out of SELLER_OWES_RULED (contract, "Transactions and locks") |
| both messages, or the end of the cash of a refused undo, for which `order` plans no question | the nightly rule after two runs; staff call `RetryUndoBooking`, which sends the present state at once |
| the order of two messages | nothing is needed: a final cash state and a closed row are never left |

The question needs care in `order`: `answerUndo` (`contexts/ordering/order/internal/store/undo_answer.go:78`) clears `next_ask_at` with every newer BOOKED answer, for instance the one that follows the completion of the order. An undo that a ruling wrote is safe, because its answer proves that `payment` read the decision and opened the debt in the same transaction. For cash that a ruling moved, the answer must leave the planned question in place. `dispute-holds-in-order` does that ("The second question to `payment`"); without it only the nightly rule would heal this case.

### Locks and races

The lock order of `payment` stays: order, payment rows, receipt, transfer, undo rows, seller.

| Race | What decides |
|---|---|
| A ruling against a new payout | the seller lock. The payout reads the funds after taking it: it sees the debt and is refused, or it was first and its amount has left the balance |
| A ruling against the check of a pending payout | the same lock; the check reads the debt, or was first and the payout goes out |
| The same undo decided and progressed on two consumers during a rebalance | the order lock, then the primary key |
| The end of the cash against the ruling | the order lock; whichever is second finds the final state or writes it |

## Reads

`sellerFundsSQL` gets one more column beside the fees. A join would repeat the debt for every order of the seller:

```sql
COALESCE((SELECT SUM(d.amount) FROM cash_debts d WHERE d.seller_id = w.id AND d.closed_at IS NULL), 0)::BIGINT
```

`closed_at IS NULL` is a literal, so a generic plan keeps the partial index (lesson of wave 4). `queryFunds` adds it: `HeldForRulings` = the sum, `Held` = the held money of orders + `HeldForRulings`, `Withdrawable` = max(0, `Balance` - `Held`). `fundsLocked` of the fake does the same.

| Reader | What changes |
|---|---|
| `RequestPayout` | less can be withdrawn; `FUNDS_ON_HOLD` |
| `checkPayoutCovered` in `ResolvePayout`, `Short()` in the payout queue | `SELLER_BALANCE_SHORT`, and not covered in the queue, when balance + later fees are below the held money. Today the step is COMPLETED and the field `can_complete`; see "Seams with M8" |
| `ChargeSellerFee` | nothing: a fee draws on the whole balance |
| `GetPayoutObligations` | `held_balance` and `available_balance` follow |
| `GetWalletBalance` | `held` = min(`Held`, max(`Balance`, 0)) as today; `held_for_rulings` = min(`HeldForRulings`, that `held`) |
| `GetSellerWallet`, `ListLedgerEntries`, `GetOrderSettlement` | nothing: a debt is no entry |

`held_for_rulings` is the most of the held money that a ruling explains. When the wallet is smaller than all holds together, it says nothing about which order the rest belongs to; the page shows it as "Trong đó".

### Worked numbers

The cash return of the plan: value 82396 = 75290 cash and 7106 xu, platform voucher 10377. The cash order O1 was credited with 87000 and is not released, so after the undo it stands at 69517. O2 is released with 300000.

| Case | Balance | Held inside | `withdrawable` | `held` | `held_for_rulings` |
|---|---|---|---|---|---|
| before the ruling | 369517 | 69517 | 300000 | 69517 | 0 |
| ruled | 369517 | 144807 | 224710 | 144807 | 75290 |
| ruled, then a plan fee of 299000 | 70517 | 144807 | 0 | 70517 | 70517 |
| ruled, without O2 | 69517 | 144807 | 0 | 69517 | 69517 |
| ruled, no entry in the wallet at all | 0 | 75290 | 0 | 0 | 0 |
| confirmed by the buyer, or closed by staff | 369517 | 69517 | 300000 | 69517 | 0 |

A payout that was requested before the ruling:

| Requested | Balance after it | The check | After a rejection |
|---|---|---|---|
| 200000 | 169517 | passes, 144807 is covered | - |
| 300000 | 69517 | `SELLER_BALANCE_SHORT` | 224710 can be asked for again |

## Seams with M8

M7 writes no line in the payout code: `checkPayoutCovered` and `Short()` read the funds, and the debt is in them.

| | On `main` today | With M8 |
|---|---|---|
| step of the check | COMPLETED | APPROVED |
| field of the queue | `can_complete` | `can_approve`; `can_complete` is removed |
| a ruling after that step | the money is out | the payout still goes out: COMPLETED is recorded without a check of the money, and the debt holds what is left and what comes later. Until then staff read `PayoutQueueRow.money_short` (21) as a badge, with a pointer to the failure NOT_SENT |
| a payout that fails after its approval | does not exist | the money is back in the wallet, and the debt holds it at once |

So with M8 a ruling no longer stops a payout that staff approved already. In the case of 300000 above, a payout that was approved before the ruling goes out; 69517 stay in the wallet, all of it held, and the row has `money_short` until the transfer.
The requirement and its scenario name the rule and not the step. `TestAPendingPayoutMustCoverTheCashDebt` calls the step that checks: whoever merges second sets it to the one of `main`, COMPLETED or APPROVED, with the field of the queue. The amounts stay.
`TestAnErasedSellerKeepsHisCashDebt` calls `EraseSellerPayouts` on `main` today and `EraseAccount` once M8 is in, which replaces it. Whoever merges second changes the call.
The new tests get their stores from `storetest.PostgresLedger` and the rigs and call no constructor: M8 gives `NewPgAttemptStore`, `NewPostgresSettlementLedger` and `NewPostgresWalletRepository` one more argument.
`money-reconciliation` "The money of an order is compared undo by undo" is in a delta of both steps. Whoever archives second merges both texts.

## Nightly rule `cash_debt`

Subject `<order>/<undo>`, in `P/reconcile/cash_debt.go`.

| `order` says | `payment` has | Result |
|---|---|---|
| SELLER_OWES_RULED | an open debt of the money of the undo | equal |
| SELLER_OWES_RULED | no open debt, or another amount | difference |
| every other state | no open debt | equal |
| every other state, no such undo or no such order | an open debt | difference |

- `undosOf` reads the open amount with `LEFT JOIN cash_debts d ON d.undo_id = u.undo_id AND d.closed_at IS NULL`, in the one snapshot of `OfOrders`.
- A new step `openDebts` walks `OrdersWithOpenDebt(ctx, after, limit)` in pages of 200 and compares these orders by id. So a debt that nobody closed is found after months too. A debt that is missing is found while its order lies in the period of 3 days, and then stays an open item until it is right.
- `OrdersWithOpenDebt` reads the whole partial index once a night: `SELECT DISTINCT order_id FROM cash_debts WHERE closed_at IS NULL AND order_id > $1 ORDER BY order_id LIMIT $2`. It needs no index of its own.
- A message on its way gives no item: two runs 15 minutes apart must see a difference, and the question of `order` comes after 10.
- An undo that `payment` never booked is named by `undo_booking` too. Both are true: the booking and the hold are missing.

Runbook, new part after `undo_batch`: "`cash_debt`: the wallet of a seller is held for a ruling and should not be, or the other way round. Ask again: the question carries the state of the cash. Another amount, or an undo that `order` does not name: a bug. Keep the item." "Ask again" is defined there; the button is not shown for such an undo, so it is the call `RetryUndoBooking`.
`ReconciliationOpenItems` covers the rule, because its gauge follows the list `Rules`. This change adds no alert.

## Erased sellers

`UserErased` masks the bank details of payouts and touches neither books nor debts. A ruling after the erasure opens the debt as for everybody. The wallet of an erased seller is empty, because `identity` refuses a deletion while money is in it, so the debt holds only what may still come; staff end the cash with `CloseCashClaim`, which closes the debt.
A seller who owes by ruling cannot delete his account: `order` counts the cash in `open_returns`. `payment` adds no reason of its own.
An erased buyer cannot confirm the cash any more. `payment` does not notice: the debt stays open until staff end the cash with `CloseCashClaim` (Q8 of the contract).

## Tests

| Kind | Where |
|---|---|
| Messages, both stores | `P/settlement/cash_debt_test.go` with `eachUndoRig`; the debt is read through `SellerFunds` |
| Golden files of `order` | `P/settlement/order_contract_test.go`: `undo_decided_ruled_cash`, `undo_decided_ruled_provider`, `undo_progressed_ruled` |
| Funds, payouts, races, plan, constraints | `P/store/cash_debt_pg_test.go` |
| Any order of payouts, fees, refunds and debts | `P/store/wallet_property_test.go`, two more steps in the model: open and close a debt |
| Nightly rule | `P/reconcile/cash_debt_test.go` |
| Whole step on `dev` | `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A ruling on reported cash holds the wallet until the buyer confirms`, built by the e2e lane of `disputes-in-apps`. It is red until every lane is merged |

## Decisions

1. **`SetCashDebt` takes the row and not the undo id.** Both callers have just locked and saved the row; reading it again would cost a statement for every cash undo.
2. **An open debt follows a corrected undo.** An undo that was refused can come back with other parts under its id; the hold would keep the wrong amount until the cash ends. A closed debt is never touched.
3. **The state of a question wins over its body.** `UndoMoneyRepeated` carries the first body byte for byte, so its stage can be months old.
4. **`payment` confirms no debt to `order`.** One more field and version in `UndoMoneyChanged` would heal within an hour what the second message heals within ten minutes and the nightly rule within a day.
5. **The plan names `cash_debts(undo_id, seller_id, amount, closed_at)`.** `order_id` and `opened_at` are added: the comparison pages by order, and staff see how long it waits.
6. **The refusal `FUNDS_ON_HOLD` keeps its code and its English message**, "amount is held while its orders can be returned", which a step of `payout_hold.feature` compares word by word and no person reads. The Vietnamese text of the seller app names only the return window today (`apps/seller/src/features/seller/actions.ts:93`); `disputes-in-apps` owns it.
7. **No field in the payout queue.** `SELLER_BALANCE_SHORT` and the present field of the queue already tell staff that the money does not cover the payout. The row belongs to M8, which adds `money_short` for a payout that is approved.
