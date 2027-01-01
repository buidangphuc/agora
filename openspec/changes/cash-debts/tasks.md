Needs `dispute-contract`: the field `held_for_rulings` and the golden files of a ruling. Runs beside `dispute-holds-in-order`, `disputes-hold-first`, `notices-of-disputes` and the app lanes of `disputes-in-apps`.
One lane, in its own worktree. It owns `contexts/payment/**` and `docs/runbooks/reconciliation.md` and edits nothing else. 1 to 5 one after another.

## 1. Table

- [x] 1.1 Compare the blocks of the deltas and the next free number of the migrations with `main`, and with M8 when it is merged; copy a changed block again, and take the step of the payout check from `main` ("Seams with M8"). New tests use `storetest.PostgresLedger` and the rigs, never a constructor
- [x] 1.2 Red: 19 tables in `store/schema_pg_test.go`; the rows that cannot be in `store/cash_debt_pg_test.go` `TestACashDebtRefusesRowsThatCannotBe` (integration)
- [x] 1.3 Migration `cash_debts` up and down

## 2. Opening and closing

- [x] 2.1 Red: `settlement/cash_debt_test.go` in both stores: every row of "Which message does what", messages twice and in every order, the corrected undo (unit with the fake, integration with Postgres)
- [x] 2.2 Red: `TestTheRulingsThatOrderSendsOpenADebt` in `settlement/order_contract_test.go` on the golden files of `order` (contract)
- [x] 2.3 Red: `TestAnUndoAndItsDebtAreOneTransaction` in `store/cash_debt_pg_test.go` (integration)
- [x] 2.4 `store/cash_debt.go` with `SetCashDebt` and the two writes, `UndoTx`, `BookUndoIn`, `MoveCashIn`; `store/fake/cash_debt.go`, the map and its copy for a failed run
- [x] 2.5 `settlement/handler.go`: the stage of `UndoDecided`, SELLER_OWES_RULED of `UndoProgressed`. `TestOneUndoStaysWithinItsStatements` stays at 14

## 3. Funds

- [ ] 3.1 Red: the cases of "Worked numbers" in `store/cash_debt_pg_test.go` and `store/payout_obligations_test.go`; `TestAPendingPayoutMustCoverTheCashDebt` at the step that checks the money on `main`; the race of a payout and a ruling; the generic plan (integration)
- [ ] 3.2 Red: opening and closing a debt as steps of `store/wallet_property_test.go` (property)
- [ ] 3.3 `sellerFundsSQL`, `queryFunds`, `Withdrawal`, `fundsLocked`; 1,000 closed debts in `TestFundsOfAManyOrderSellerAreFast`
- [ ] 3.4 Red then green: `rpc/cash_debt_wallet_test.go`, the field of `GetWalletBalance` (unit, integration)

## 4. Nightly rule

- [ ] 4.1 Red: `reconcile/cash_debt_test.go`; a ruled and a confirmed cash return in `cashSeries` of `reconcile/money_test.go` (integration)
- [ ] 4.2 `ReconciledUndo.CashDebt`, `OrdersWithOpenDebt`, `reconcile/cash_debt.go`, the five lines in `money.go`
- [ ] 4.3 `docs/runbooks/reconciliation.md`: the part `cash_debt`

## 5. Manifests and proof

- [ ] 5.1 `FEATURES.yaml` of `payment`: one entry per scenario, in one block
- [ ] 5.2 `README.md` of `payment`: the hold, `GetWalletBalance`, `GetPayoutObligations`, the line of consumed events, twelve rules, the table `cash_debts`, the number of the last migration
- [ ] 5.3 `make check UNIT=payment` with no skipped test
- [ ] 5.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 6. e2e

- [ ] 6.1 Nothing of its own here. The scenario `Disputes: A ruling on reported cash holds the wallet until the buyer confirms` is written red and proven on `dev` by the e2e lane of `disputes-in-apps`, which needs this change
