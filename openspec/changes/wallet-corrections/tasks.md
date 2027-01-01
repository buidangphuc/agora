Needs `seller-money-contract`. Runs beside the other lanes. Order of the merges: 1, 8, 2, then this one. 1 first, then 2 to 4 one after another.

## 1. Red first

- [ ] 1.1 `store/adjustment_pg_test.go` `TestACorrectionIsOneBalancedBatch` and `TestACorrectionIsBookedOnce`. Red because nothing writes a correction (integration)
- [ ] 1.2 `store/debt_writers_test.go` `TestEveryWriterOfASellerEntryLooksAtTheDebt`. Red because `inUndoTx` does not call `AfterEntries` (unit)

## 2. Store

- [ ] 2.1 `CreateAdjustment` in `store/adjustment.go` and its twin; 1.1 green on both stores
- [ ] 2.2 Red then green: targets, missing bookings, what is settled, one correction for a batch and for an item, one repayment for a bank reference, an open payout before a write-off, a debt without a row, erased seller, races with two keys and a failed outbox write (`store/adjustment_pg_test.go`, integration); the pure parts, with `explainedBy` for every kind (`store/adjustment_test.go`, unit)
- [ ] 2.3 Red then green: `AfterEntries` at the end of `inUndoTx` in both stores (`store/undo_debt_pg_test.go`, integration); the in-memory one calls `save()` and restores after a failed run. 1.2 green; `returnPayout` stands there as "comes with payout-states" until that change is merged, then the row gets its call. The count of `store/undo_statements_pg_test.go` rises by the statements of `AfterEntries`
- [ ] 2.4 Red then green: `ReleaseOrder` tells once, with the entries of the seller of the release only (`store/released_order_pg_test.go`, integration). `store/fake/released_order.go` keeps seller and time as change 1 stores them, and the first release wins; `TestTheTwinKeepsTheFirstRelease` stays green
- [ ] 2.5 Red then green: lists, the debt of one seller, and the plans of the reads (`store/debts_pg_test.go`, `store/adjustment_pg_test.go`, integration)

## 3. Service and RPC

- [ ] 3.1 Red: `rpc/adjustment_test.go`: callers, own wallet, fields, an unknown target without an audit entry, audit first and its metadata, the eight refusals, an internal error of each of the three calls without a value in its text, no text in the log; `rpc/debts_test.go`; `rpc/wallet_balance_test.go` with the debt (unit)
- [ ] 3.2 `payment/adjustment.go`, `WithCorrections`, `rpc/{adjustment,adjustment_errors,debts}.go`, field 20 in `rpc/wallet_ledger.go`; the constants `ADJUSTMENT_*` in a block of their own at the end of `rpcerr/rpcerr.go`, their cases in `rpc/{refusal_reasons,error_table}_test.go`, the rows `ADJUSTMENT_*` of `refusal-reasons.json`; `payment.wallet_adjust` leaves `auditNamesWithoutAWriter`; `go test ./contracts/...`
- [ ] 3.3 Red then green: `app/corrections_wiring_test.go`, then `app/app.go` (integration)

## 4. Nightly comparison

- [ ] 4.1 Red: `reconcile/wallet_test.go`: a settled item stays away, comes back with another text, two faults of one undo, a second fault of the order that stays, a corrected order with a missing compensation and with a wrong commission, an old order that a correction made wrong, a sale for the wrong seller, the three rules, no seller in a text (integration)
- [ ] 4.2 `store/reconcile_wallet.go`; `Rules`, joining, settled texts, `batchText`, `compareZero` in `reconcile/money.go`; `TestConsistentBooksGiveNoItem` with a correction, a repayment and a write-off; the helper `payout` of `reconcile/money_test.go` belongs to `payout-states`
- [ ] 4.3 On top of `payout-states`: `TestACorrectedPayoutMovesOn` (integration)
- [ ] 4.4 Before the merge and before the archive: when `cash-debts` of M7 is on `main`, copy the block "The money of an order is compared undo by undo" from `main` again and add only the rows, sentences and scenarios of this change; the rule `cash_debt` stays

## 5. Docs and proof

- [ ] 5.1 The runbook, with the query of the seller beside each rule, and the alerts page as in the design; README of `payment`: rows of the three calls and of `GetWalletBalance`, the event row of `SellerBalanceChanged`, the rules, the tables `wallet_adjustments`, `wallet_adjustment_items`, `seller_debts`
- [ ] 5.2 One entry per scenario in `FEATURES.yaml` of `payment`, in an own block
- [ ] 5.3 `make check UNIT=payment` green with no skipped test
- [ ] 5.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 6. e2e, written by `seller-money-e2e-and-removals`

Listed here so that nothing is lost; no file of `e2e` is changed in this lane.

- [ ] 6.1 `admin/wallet_corrections.feature`: `Wallet corrections: A correction opens a debt and a write-off closes it`
