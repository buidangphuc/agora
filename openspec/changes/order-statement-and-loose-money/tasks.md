Needs `seller-money-contract`, also for the seller and the time of a release in the in-memory ledger (its task 3.8), and is merged at any time after it. Runs beside `payout-states` and `wallet-corrections`; the three share no Go file. M6 and M7 change none of these files.

## 1. The statement

- [x] 1.1 Red: `store/order_statement_test.go`: `StatementFor` over the choice of the seller, the sale of the wrong seller, the worked order, a correction, both kinds of cash order, a lost cash parcel, an unpaid cancel and a batch of a kind without a line (unit)
- [x] 1.2 `store/order_statement.go`: `StatementRecord`, `StatementReader`, `OrderStatement`, `StatementFor`, `ErrNoStatement`
- [x] 1.3 Red: `store/order_statement_pg_test.go` over both stores: cash given back, release before and after the credit, a random series against the lines of the wallet, two sellers in one order, reads that write nothing, the plan of the three reads (integration)
- [x] 1.4 `OrderStatement` in the interface `SettlementLedger`, in `PostgresSettlementLedger` and in `store/fake/order_statement.go`; `GetOrderStatement` in `payment/settlement.go`
- [x] 1.5 Red then green: `rpc/order_statement_test.go` and `rpc/order_statement.go`: the answer on the wire, the table of callers, two sellers of one order read by both and by staff, a faulty order for its seller and for a stranger with the log beside it (unit)

## 2. Money that fits no order

- [ ] 2.1 Red: `payment/loose_money_test.go`: wrong amount, two orders in one payment, the ways out of a stuck transfer, late money in each order of arrival, two receipts at once, an unknown attempt, a failed outbox write (integration)
- [ ] 2.2 `store/receipt.go`: `created_at` of a row is `clock_timestamp()`; `tellLoose` after each row
- [ ] 2.3 `store/provider_refund.go`: the version rises with the announced state; `tellLoose` in `SaveRefundTry` and `DecideProviderRefund`; `store/undo_progress.go`: `tellLoose`
- [ ] 2.4 The twin in `store/fake/attempts.go`; the scenarios that need no lock run on both stores

## 3. Docs and proof

- [ ] 3.1 README of `payment`: a row for `GetOrderStatement`, a row for the event, "Refunds through the provider", the tables that the statement reads
- [ ] 3.2 `FEATURES.yaml` of `payment`: one entry per scenario
- [ ] 3.3 `make check UNIT=payment` green with no skipped test
- [ ] 3.4 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

No e2e scenario here: `gateway` routes the call with `seller-money-access`, and `seller-money-e2e-and-removals` reads the commission from the statement and adds the statement of a cash order.
