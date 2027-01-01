Stands on `main` at `d87e2b595`. First of the step: `dispute-holds-in-order`, `disputes-hold-first`, `cash-debts`, `notices-of-disputes` and `disputes-in-apps` start from its commit.
Its own scenarios are contract and word tests. The e2e scenarios of the step are listed in the design and are built by the e2e lane of `disputes-in-apps`.

## 1. Contract

- [x] 1.1 Compare numbers, lines and every block of the deltas with `main`, and with M6 and M8 when one of them is merged; copy a changed block again
- [x] 1.2 Red: `contracts/platform/order/v1/dispute_hold_contract_test.go` (new: both RPCs, their comments, `OrderUndo` 45 to 50, `ReturnChanged` 45 and 46); the value 20 of `UndoStage`, `UndoAction` and `UndoQueue` and the comments in `undo_stage_contract_test.go`; the whole shape of `ReturnChanged` in `goodwill_contract_test.go` (contract)
- [x] 1.3 Red: `contracts/platform/engagement/v1/dispute_changed_contract_test.go` (new); the shapes and comments of `Dispute`, `ResolveDisputeRequest`, `CreateDispute`, `ResolveDispute`, `GetDispute` and `ListOrderDisputes` in `trust_compat_test.go`, without the words "OPEN to RESOLVED is also allowed" (contract)
- [x] 1.4 Red: `contracts/platform/notification/v1/dispute_notice_contract_test.go` (new); `money_notice_contract_test.go` lets the codes 130 to 149 to it. `contracts/platform/payment/v1/dispute_wallet_contract_test.go` (new: field 4 and its comment) (contract)
- [x] 1.5 `order.proto`, `engagement.proto`, `events.proto`, `notification.proto`, `payment.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [x] 1.6 Red then green: `return.dispute_hold_close` in `audit-catalogue.json`, `auditx`, the comment of `audit.proto` with its count, and `auditCatalogue.ts` (contract, `TestTheCatalogueIsTheSharedList`)

## 2. What keeps the other units green

- [x] 2.1 Red then green in `order`: the rows of a disputed claim and a disputed cash in `store/stage_test.go`, the field `Disputed`, the first row of `StageOfClaim`, which now takes the return, and of `StageOfUndo`; its caller in `rpc/undo_list.go` (unit)
- [x] 2.2 Red then green in `order`: `events/dispute_events_test.go` (new) with the golden files of `ReturnChanged`, `UndoProgressed` and a ruling in `UndoDecided`, the event id `return-disputed`, `previous_stage` and `order_money_held` in the builders, `WasDisputed`, `DisputeID` and `At` in `ReturnChange` (contract)
- [x] 2.3 Red then green in `engagement`: `events/dispute_changed.go` with its test and six golden files of the whole envelope, without a principal (contract)
- [x] 2.4 `notification`: 22 fields in `notice_code_pg_test.go`, `ruled_provider` and `ruled_cash` in `order_golden_test.go` with the codes of today, IN_DISPUTE in `namedStages`, the codes 130 to 137 in `notYetWritten` of `audience_test.go`
- [x] 2.5 Both RPCs in `internalRPCs` of `rpc_classification_test.go`; `go test` of `contracts`, `edge/gateway`, `order`, `engagement` and `notification` green

## 3. Words

- [ ] 3.1 Red: `views/disputes.test.ts` (new) for stage, facts, notices and awards; the stage and the codes in `undos.test.ts`, `notifications.test.ts` and `UndoCard.test.tsx`; in the last also the fact AWARDED for a part of 400000 of which 397000 were asked (unit, vitest)
- [ ] 3.2 The label sets in Vietnamese and English as one block at the end of each set; `undos.ts`, `notifications.ts`, `disputes.ts`, the tone of the badge
- [ ] 3.3 The sentence of SELLER_OWES_RULED in `UndoSection.test.tsx` of the buyer app and `SellerReturns.test.tsx` of the seller app
- [ ] 3.4 `npm run check` of `packages/web` and of the three apps, because a missing text stops each of them

## 4. Proof and docs

- [ ] 4.1 One entry per scenario in `contracts/FEATURES.yaml`; `contracts/README.md`, also its line about the codes 100 to 118
- [ ] 4.2 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
