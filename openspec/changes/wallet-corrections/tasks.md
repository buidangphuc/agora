Needs `seller-money-contract`. Runs beside the other lanes. Order of the merges: 1, 8, 2, then this one. 1 first, then 2 to 4 one after another.

## 1. Red first

- [x] 1.1 `store/adjustment_pg_test.go` `TestACorrectionIsOneBalancedBatch` and `TestACorrectionIsBookedOnce`. Red because nothing writes a correction (integration)
- [x] 1.2 `store/debt_writers_test.go` `TestEveryWriterOfASellerEntryLooksAtTheDebt`. Red because `inUndoTx` does not call `AfterEntries` (unit)

## 2. Store

- [x] 2.1 `CreateAdjustment` in `store/adjustment.go` and its twin; 1.1 green on both stores
- [x] 2.2 Red then green: targets, missing bookings, what is settled, one correction for a batch and for an item, an item whose order was corrected since the last run, `order_zero` beside another open item, a repeat that names the settled items again, a balance that changed for each reason and the order of this check, a repayment above the debt and without one, an open payout before a write-off, a debt without a row, erased seller, races with two keys and a failed outbox write (`store/adjustment_pg_test.go`, integration); the pure parts, with `explainedBy` for every kind (`store/adjustment_test.go`, unit)
- [x] 2.3 Red then green: `AfterEntries` at the end of `inUndoTx` in both stores (`store/undo_debt_pg_test.go`, integration); the in-memory one calls `save()` and restores after a failed run. 1.2 green; `returnPayout` stands there as "comes with payout-states" until that change is merged, then the row gets its call. The count of `store/undo_statements_pg_test.go`, 14 on `main`, rises by the statements of `AfterEntries`
- [x] 2.4 Red then green: `ReleaseOrder` tells once, with the entries of the seller of the release only (`store/released_order_pg_test.go`, integration). `store/fake/released_order.go` keeps seller and time as change 1 stores them, and the first release wins; `TestTheTwinKeepsTheFirstRelease` stays green
- [x] 2.5 Red then green: lists, the debt of one seller, and the plans of the reads (`store/debts_pg_test.go`, `store/adjustment_pg_test.go`, integration)

- [x] 2.6 Red then green: `ListOpenItems` in both stores with the filters, the settled ones, a missing booking, `compare_again` with older texts and without an amount, an erased seller and `other_item_first` (`store/reconciliation_items_pg_test.go`, integration)

## 3. Service and RPC

- [x] 3.1 Red: `rpc/adjustment_test.go`: callers, own wallet, fields, an unknown target without an audit entry, audit first and its metadata, the nine refusals, a cursor of another list, an internal error of each of the four calls without a value in its text, no seller and no amount in the log; `rpc/debts_test.go`; `rpc/wallet_balance_test.go` with the debt (unit)
- [x] 3.2 `payment/adjustment.go`, `WithCorrections`, `rpc/{adjustment,adjustment_errors,debts,reconciliation_items}.go`, field 20 in `rpc/wallet_ledger.go`; the constants `ADJUSTMENT_*` in a block of their own at the end of `rpcerr/rpcerr.go`, their cases in `rpc/{refusal_reasons,error_table}_test.go`, the rows `ADJUSTMENT_*` of `refusal-reasons.json`; `payment.wallet_adjust` leaves `auditNamesWithoutAWriter`; `go test ./contracts/...`
- [x] 3.3 Red then green: `app/corrections_wiring_test.go`, then `app/app.go` (integration)

## 4. Nightly comparison

- [x] 4.1 Red: `reconcile/wallet_test.go`: a settled item stays away, comes back with another text, two faults of one undo, a second fault of the order that stays, an order whose goods are undone and its shipping is not, online, after a goodwill refund, in cash and with a correction, a corrected order with a missing compensation and with a wrong commission, an old order that a correction made wrong, a correction through `order_zero` that is taken back, a line corrected before the first run with the right amount and with another one, one fault under `undo_batch` and `order_zero`, a sale for the wrong seller, the amount of each of the five rules and of a second fault, the three rules, no seller in a text (integration)
- [x] 4.2 `store/reconcile_wallet.go`; `Rules`, joining, settled texts, the amounts and `SaveAmounts`, `batchText`, `compareZero` in `reconcile/money.go`; `TestConsistentBooksGiveNoItem` with a correction, a repayment and a write-off; the helper `payout` of `reconcile/money_test.go` belongs to `payout-states`
- [x] 4.3 On top of `payout-states`: `TestACorrectedPayoutMovesOn` (integration)
- [x] 4.4 Before the merge and before the archive: when `cash-debts` of M7 is on `main`, copy the block "The money of an order is compared undo by undo" from `main` again and add only the rows, sentences and scenarios of this change; the rule `cash_debt` stays Neither was on `main` at the archive; `plans/money-flows/run/wave-8.md` lists this work for the second to merge.
- [x] 4.5 Merge with M6 and M7: take `main` in, then the list of the design, "Merge with M6 and M7": what `payout-states` 3.6 left of their new tests, the number of `TestOneUndoStaysWithinItsStatements`, the list of the writers; `make check UNIT=payment`. Not needed while neither is on `main`; then the second to merge does it (integration) Neither was on `main` at the archive; `plans/money-flows/run/wave-8.md` lists this work for the second to merge.

## 5. Docs and proof

- [x] 5.1 The runbook, with the query of the seller beside each rule, and the alerts page as in the design; README of `payment`: rows of the four calls and of `GetWalletBalance`, the event row of `SellerBalanceChanged`, the rules, the tables `wallet_adjustments`, `wallet_adjustment_items`, `seller_debts`, `reconciliation_amounts`
- [x] 5.2 One entry per scenario in `FEATURES.yaml` of `payment`, in an own block, and there the entry "Finance rights: Nobody corrects the own wallet" with `TestNobodyCorrectsTheOwnWallet`. The present entries "Finance rights: Each permission opens its own calls", "A view does not decide", "Every decision is audited" and "The service path" get the tests of `rpc/adjustment_test.go` and `rpc/debts_test.go` that `finance-staff-access` names
- [x] 5.3 `make check UNIT=payment` green with no skipped test
- [x] 5.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 6. e2e, written by `seller-money-e2e-and-removals`

Listed here so that nothing is lost; no file of `e2e` is changed in this lane.

- [x] 6.1 `admin/wallet_corrections.feature`: `Wallet corrections: A correction opens a debt and a write-off closes it` Written in `seller-money-e2e-and-removals`; runs on `dev` after the merge.
