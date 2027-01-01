Stands on `main` at `d87e2b595`. First of the step: every other change of M6 needs it. One lane, W. Files: design, "Who owns which files".

## 1. Contract

- [x] 1.1 Compare the numbers of the last table of the design with `origin/main` and the notes of M7 and M8. Again only when `main` moved in `contracts/platform/{order,listing,notification}`
- [x] 1.2 Red: `contracts/platform/order/v1/return_lines_contract_test.go`, `contracts/platform/listing/v1/return_stock_contract_test.go`, the codes 120 and 121 and parameter 22 in `contracts/platform/notification/v1/money_notice_contract_test.go`; the walk over strings in `undo_contract_test.go`, `goodwill_contract_test.go` and `undo_stage_contract_test.go` goes into nested messages (contract)
- [x] 1.3 `order.proto`, `listing.proto`, `notification.proto` as in the design, with the changed comments of `ReturnKind`, `reason`, `refund_amount`, `reason_code` and `asked_value`; `contracts/testdata/return-asks.json`; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [x] 1.4 The one-commit edits in files of other lanes: `notice_code_pg_test.go` sets and counts 21 parameters, `audience_test.go` skips 120 and 121 by name, `rpc_classification_test.go` lists `ReturnStock` and `RecordGoodsBack`; `go test ./contracts/... ./edge/gateway/... ./contexts/messaging/notification/...` green

## 2. Words

- [ ] 2.1 Red: `views/undos.test.ts`, `views/returnForm.test.ts`, the new sets in `views/labels.test.ts`, 120, 121 and `units` in `views/notifications.test.ts` (unit, vitest)
- [ ] 2.2 The label sets in Vietnamese and English, `mapUndo` with lines, kind and stock, `undoTitle`, `lineText`, the new facts, the sentences for an amount of 0, `views/returnForm.ts` with `quoteLines`, `amountAsk` and `kindNote`, the parameter and the two phrases in `views/notifications.ts`
- [ ] 2.3 The two seller tests that write a whole `ViewUndo` get the new fields

## 3. Components

- [ ] 3.1 `QuantityPicker` moves with its test from `apps/buyer/src/components/ui` to `packages/web/ui/src/adapters`, with `itemName`, `describedBy` and the empty state (`value` null: red first with a typed 0 and the first step in both directions); `RadioOption.testId` in `Radio.tsx` with its test; its importers and its path in `apps/buyer/FEATURES.yaml` follow in the same commit
- [ ] 3.2 Red then green: `LineQuantityList` (component, axe, 375 px), the row "Sản phẩm", the title, the shipping fee and the facts of a claim without goods in `UndoCard`

## 4. Proof and docs

- [ ] 4.1 One entry per scenario in `contracts/FEATURES.yaml` and `apps/buyer/FEATURES.yaml`; `contracts/README.md`
- [ ] 4.2 `npm run check` of `packages/web` and of the four apps, because a missing text stops each of them
- [ ] 4.3 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
