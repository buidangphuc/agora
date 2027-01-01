Needs `return-lines-contract`; part 5 also `stock-comes-back-by-part`. One lane, O, three merges: A = 1 and 2, B = 3 and 4, C = 5. Files: design of `return-lines-contract`, "Who owns which files". Another session may work in `contexts/ordering` for M7: the files that both edit stand in the same design.

## 1. The red test and the ground

- [ ] 1.1 Red first: `O/store/return_lines_pg_test.go` `TestAUnitCannotBeReturnedTwice`, one after the other and eight at once. It is red because a claim cannot name a line: today the second line covers the second claim. It stays red until 3.2 (Postgres)
- [ ] 1.2 The shared builders of orders, `user_erasure_test.go`, `migration_test.go` and every fixture without items give each order its lines; nothing else changes, all tests green
- [ ] 1.3 Red then green: `Spread`, `WithLines`, `LineParts`, `GoodsAtMost`, `NotCounted` in `undocalc`, the new vectors, the example of the plan, and the property test with stored lines (unit, property)

## 2. Lines are kept

- [ ] 2.1 Migration `0013_return_lines`, up and down, with orders from before (Postgres). Compare the number with `main` before the merge
- [ ] 2.2 Red then green: placement with value, place and reservation of each line; the insert that refuses a wrong sum
- [ ] 2.3 `readUndoInput` and `ReadUndoInputs` with items, claim lines, undone units; the test of the fixed number of queries names the new statements
- [ ] 2.4 `PlanUndo` on the stored lines; `TestPlanUndo` keeps its amounts. Merge A: `make check UNIT=order` green, apart from 1.1 in a skipped state with the name of task 3.2

## 3. Claim and decision

- [ ] 3.1 Red: `claim_table_test.go` over the whole product of the tables, `undo_property_test.go` with units in random order, `TestARequestIsMadeOnce`, `TestAKeyStandsForItsClaim` (unit, property, Postgres)
- [ ] 3.2 `ClaimAsk`, `PlanClaim`, `Free`, `ClaimLimit`, `FullAward`, `CreateReturnCapped` with the key; 1.1 turns green and its skip goes
- [ ] 3.3 `RefundDecision` and `decideRefund`; `writeUndo` with lines, `asked_value` and the stock state; the comparison of amounts and the faked unit go
- [ ] 3.4 Red then green: the two rulings in `dispute_test.go`; the older tests of rulings keep their amounts
- [ ] 3.5 The store in memory on the same functions; its own split goes
- [ ] 3.6 Handler of `CreateReturnRequest` and `QuoteUndo`; the three reasons in `errors.go` and in `contracts/testdata/refusal-reasons.json` (after the texts of lanes B and S); the test that compares with `return-asks.json`

## 4. What others read

- [ ] 4.1 Red then green: lines, kind, titles by reader and actions in `undo_list.go`, `undo_work.go`, `undo_actions.go`; `TestAnActionIsOfferedExactlyWhenItIsAccepted` walks RECORD_GOODS_BACK and both kinds of a claim
- [ ] 4.2 Red then green: lines in `UndoDecided` and `ReturnChanged`, also for CLOSED; the golden files
- [ ] 4.3 The quote property test with claims of both kinds: the decision gives what the quote said (property)
- [ ] 4.4 `undo-series.json` with lines and the five new kinds; `contexts/payment/payment/internal/settlement/kept_compensation_test.go`; `go test ./contexts/payment/...` green without a change of its code. Merge B

## 5. Goods back

- [ ] 5.1 Red: `goods_back_pg_test.go`, `goods_back_test.go` in `order` and `rpc`, `principal_test.go` (Postgres, unit)
- [ ] 5.2 `RecordGoodsBack`, the inline call, `SweepOwedStock` with its component, `upstreamtest` with `ReturnStock`
- [ ] 5.3 The gauge, `StockReturnOwed` in both alert files, `docs/runbooks/alerts.md`
- [ ] 5.4 Red then green: `returned_stock`, `docs/runbooks/reconciliation.md`
- [ ] 5.5 Red then green: the route in the gateway with its three tests and its README

## 6. Proof and docs

- [ ] 6.1 One entry per scenario in `contexts/ordering/order/FEATURES.yaml`, `edge/gateway/FEATURES.yaml` and `contexts/payment/payment/FEATURES.yaml`; the entries of renamed scenarios and tests follow; README of `order` (cap, split, sweeps, comparison, calls)
- [ ] 6.2 Search: no `SplitClaim` outside a claim without goods, no amount 0 that means "all that is left", no comparison of undone goods with paid goods outside `undocalc`
- [ ] 6.3 `make check UNIT=order`, `UNIT=gateway`, `UNIT=payment` with real stores; `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
