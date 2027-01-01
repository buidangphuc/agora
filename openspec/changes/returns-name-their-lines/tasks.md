Needs `return-lines-contract`. Three lanes, as in "Order of the work" of the design. U = part 0. O = parts 1 to 6 in three merges: A = 1 and 2 (1.3 needs U), B = 3 and 4, C = 5 (needs `stock-comes-back-by-part`). G = part 7; 7.3 needs merge A, 7.4 the gauge of 5.3. Files: design of `return-lines-contract`, "Who owns which files". Another session may work in `contexts/ordering` for M7: the files that both edit stand in the same design.

## 0. Lane U: the calculation
- [x] 0.1 Red then green: `Spread`, `WithLines`, `LineParts`, `GoodsAtMost`, `NotCounted`, goods that close by units or by amount and shipping by units only in `undocalc`, the new vectors, the example of the plan, and the property test with stored lines (unit, property)
- [x] 0.2 `contexts/payment/payment/internal/settlement/kept_compensation_test.go` with the numbers of the design, its entry in `contexts/payment/payment/FEATURES.yaml`; `go test ./contexts/payment/... ./packages/go/pkg/undocalc/...` green without a change of the code of `payment`

## 1. The red test and the ground

- [x] 1.1 Red first: `O/store/return_lines_pg_test.go` `TestAUnitCannotBeReturnedTwice`, one after the other and eight at once. It is red because a claim cannot name a line: today the second line covers the second claim. It stays red until 3.2 (Postgres)
- [x] 1.2 The shared builders of orders, `user_erasure_test.go`, `migration_test.go` and every fixture without items give each order its lines; nothing else changes, all tests green
- [x] 1.3 Take in lane U

## 2. Lines are kept

- [x] 2.1 Migration `0013_return_lines`, up and down, with orders from before (Postgres). Compare the number with `main` before the merge
- [x] 2.2 Red then green: placement with value, place and reservation of each line; the insert that refuses a wrong sum
- [x] 2.3 `readUndoInput` and `ReadUndoInputs` with items, claim lines, undone units; the test of the fixed number of queries names the new statements
- [x] 2.4 `PlanUndo` on the stored lines; `TestPlanUndo` keeps its amounts. `TestPlanUndo` also plans an award of 397,000 goods and 3,000 shipping with `ShippingDue` false, and the undo has exactly these parts. Merge A: `make check UNIT=order` green, apart from 1.1 in a skipped state with the name of task 3.2

## 3. Claim and decision
- [x] 3.0 The helpers `claimAmount`, `claimUnits` and `claimAll`, and every test that asks for a return goes through them; no behaviour changes, all tests green, one commit of its own

- [x] 3.1 Red: `claim_table_test.go` over the whole product of the tables, `undo_property_test.go` with units in random order and with two open claims of every kind in both orders, each decided or rejected (equal parts, except returns with different faults that take the last units), `TestAClaimWithoutGoodsBlocksAReturn`, `TestARequestIsMadeOnce`, `TestAKeyStandsForItsClaim` (unit, property, Postgres)
- [x] 3.2 `ClaimAsk` with its two checks, `PlanClaim`, `Free`, `ClaimLimit`, `ClaimedWithoutGoods`, `FullAward`, `reserved` by line, `CreateReturnCapped` with the key; 1.1 turns green and its skip goes
- [x] 3.3 `RefundDecision` and `decideRefund`; `writeUndo` with lines, `asked_value` and the stock state; the comparison of amounts and the faked unit go; `cash_sale_pg_test.go` and `goodwill_test.go` return units where they close goods, and the new case of the sold count is red first; red then green in `goodwill_test.go`: what a rejected return holds, goods by its free units and never the fee; `go test ./contexts/analytics/...` green without a change of its code
- [x] 3.4 Red then green: the four rulings in `dispute_test.go`; the older tests of rulings keep their amounts
- [x] 3.5 The store in memory on the same functions; its own split goes
- [x] 3.6 Handler of `CreateReturnRequest` and `QuoteUndo`; the four reasons in `errors.go` and in `contracts/testdata/refusal-reasons.json` (after the texts of lanes B and S); the test that compares with `return-asks.json`

## 4. What others read

- [x] 4.1 Red then green: lines, kind, titles by reader and actions in `undo_list.go`, `undo_work.go`, `undo_actions.go`; `TestAnActionIsOfferedExactlyWhenItIsAccepted` walks RECORD_GOODS_BACK and both kinds of a claim
- [x] 4.2 Red then green: lines in `UndoDecided` and `ReturnChanged`, also for CLOSED; the golden files
- [x] 4.3 The quote property test with claims of both kinds and every reason, OTHER too: the decision gives what the quote said (property)
- [x] 4.4 `undo-series.json` with lines and the five new kinds; `go test ./contexts/payment/...` green without a change of its code. Merge B
- [x] 4.5 The named example tests of the claim and decision scenarios, with their numbers, in `return_lines_pg_test.go`, `undo_lines_pg_test.go`, `goodwill_test.go`, `undo_property_test.go` and `rpc/undo_quote_test.go`

## 5. Goods back

- [x] 5.1 Red: `goods_back_pg_test.go`, `goods_back_test.go` in `order` and `rpc`, `principal_test.go` (Postgres, unit)
- [x] 5.2 `RecordGoodsBack`, the inline call, `SweepOwedStock` with its component, `upstreamtest` with `ReturnStock`
- [x] 5.3 The gauge `order.stock_owed`, with its test

## 6. Proof and docs

- [x] 6.1 One entry per scenario in `contexts/ordering/order/FEATURES.yaml`, those of lane G too; the entries of renamed scenarios and tests follow; README of `order` (cap, split, sweeps, comparison, calls)
- [x] 6.2 Search: no `SplitClaim`, no shipping in a claim without goods, no amount 0 that means "all that is left", no comparison of undone goods with paid goods outside `undocalc`
- [ ] 6.3 `make check UNIT=order` with real stores; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
## 7. Lane G: gateway, alert, nightly comparison
- [x] 7.1 Red then green: the route in the gateway with its three tests, its README and its `FEATURES.yaml`
- [x] 7.2 Red then green: `StockReturnOwed` in both alert files, `infra/observability/tests/test_stock_owed_alert.py`, `docs/runbooks/alerts.md`
- [x] 7.3 After merge A of lane O, red then green: `returned_stock`, the statement with its two sums and its plan test, `docs/runbooks/reconciliation.md` (unit, Postgres)
- [ ] 7.4 `make check UNIT=gateway`, `go test ./contexts/ordering/order/internal/reconcile/...`; the name of the gauge in the alert is that of 5.3
