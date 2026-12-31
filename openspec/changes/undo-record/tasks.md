Order: 1 to 4 in `order`, one after another; then 5, 6 and 7 can run side by side; 8 and 9 last. `UpdateReturnStatus` answers approve and reject until 8.

## 1. e2e track

- [ ] 1.1 Red: `features/order/cash_refund.feature` with its steps; the edits of the table "e2e" in the design; `pytest --collect-only`

## 2. The decision (store)

- [x] 2.1 Red: `Undone` in `packages/go/pkg/undocalc`, in the property test (unit, property); then the function
- [x] 2.2 Red: table test of `PlanUndo`: the worked order, each row of "What special cases hold", all goods undone with and without a goods part (unit, `store/undo_plan_test.go`); then `PlanUndo` and `Order.sale`
- [x] 2.3 Migration `0006_order_undos` up and down, the columns of `Order` and `OrderReturn` (integration, `migration_test.go`)
- [x] 2.4 Red: `store/undo_test.go`, `events/undo_test.go` (envelope against the descriptor) and `store/undo_property_test.go` (integration with a real store, property)
- [x] 2.5 `decideUndo`, `undoWriter`, `BuildUndoDecidedOutboxRow`; the cancel path; `RefundReturn`; `CreateReturnCapped`; `RecordDirectRefund`; sold count; wiring in `app/app.go:166-187`
- [x] 2.6 Red: `RuleReturn` in `store/return_reapprove_test.go` and `events/dispute_test.go`; then the consumer (integration)
- [x] 2.7 The in-memory repository in `store/fake/return.go` through `PlanUndo`; `ValueReturn` and the other deleted names of the design go

## 3. The cash

- [x] 3.1 Red: `store/cash_claim_test.go`, `order/cash_claim_test.go` with the silent seller of a cash return, `order/can_escalate_test.go` (unit, integration)
- [x] 3.2 `store/cash_claim.go`, the sweep, the release rule, `CanEscalate`, the seller flag, the owed xu and its gauge
- [x] 3.3 Red then green: account deletion and masking (`store/user_erasure_test.go`), `ListOrderMoney` (`store/order_money_test.go`) (integration)

## 4. RPC

- [x] 4.1 Red: `rpc/decide_return_test.go`, `rpc/cash_claim_test.go` with the attack probes (unit)
- [x] 4.2 `DecideReturn`, `ReportCashPaid`, `ConfirmCashReceived`, `CloseCashClaim`; the audit action `return.cash_close` in the four places of the design; `reason_code`; the comments of `order.proto`
- [x] 4.3 `TestUpdateReturnStatus*` in `rpc/*_test.go` become `TestDecideReturn*`, with the assertions changed only where the specs changed; list each changed assertion in the report

## 5. Gateway

- [x] 5.1 Red: the four paths in `write_once_test.go`; then the forwarders (contract)

## 6. Apps (component tests with an axe check of each changed screen)

- [ ] 6.1 seller: red `SellerReturns.test.tsx`, `returnActions.test.ts`, `domain/returnRefund.test.ts`; then the code (vitest)
- [ ] 6.2 buyer: red `ReturnRequestSection.test.tsx`, `OrderDisputeList.test.tsx`, `returns.actions.test.ts`; then the code (vitest)
- [ ] 6.3 admin: red `ReturnQueueView.test.tsx`, `actions.test.ts`, `orderFilters.test.ts`; then the code (vitest)

## 7. Manifests and docs

- [ ] 7.1 `FEATURES.yaml` of `order`: entries for every scenario of `undo-record` and `cash-refund-claims`, next to `order.cod-claims-*`. `order.cod-claims-a-settlement-outside-is-announced-once` moves to the report. Entries that go, with the
  commit trailer `Counts-Fall`: `order.rrs-refunding-a-return-on-an-order-never-paid-online-is-refused`, `order.return-endings-a-cash-on-delivery-approval-gets-no-refund-deadline`,
  `order.return-endings-the-seller-closes-an-approved-cash-on-delivery-return`, `-a-return-paid-online-cannot-be-closed-as-refunded-outside`, `-only-an-approved-return-can-be-closed-as-refunded-outside`,
  `-the-buyer-cannot-close-their-own-return`, `-an-admin-closing-a-return-is-audited-once`, `order.dispute-refund-cash-on-delivery-return-stops-at-approved`. Changed text and tests: `order.dispute-refund-re*`, `order.cod-platform-share.cps-6` to
  `cps-13`, `order.ols-*` and `order.return-endings-*` of the sold count, `order.obl-2*`, `order.oaa-*`, `order.receipt-*` that name a status, `order.cod-claims-*`
- [ ] 7.2 `FEATURES.yaml` of the apps: `frontend.srru-*`, `frontend.return-endings-the-buyer-sees-the-refund-date-and-the-outside-refund`, `uior.return-endings-a-return-settled-outside-has-its-own-badge`,
  `frontend.cod-claims-the-button-names-the-missing-money`, `frontend-quality.action-errors-a-seller-sees-the-text-of-the-refusal-reason`; new ones for the cash; `contracts.return-endings-the-new-status-and-field-keep-fixed-numbers`,
  `engagement.return-read.unit-rr-the-service-principal-cannot-change-a-return`, `payment.cod-claims-a-settlement-outside-moves-no-money` (text only)
- [ ] 7.3 README of `order` (lines 40, 59, 87, 150, 184-207), `gateway`; `docs/architecture` (tables and events), `docs/runbooks/{alerts,reconciliation}.md`

## 8. Removal of the old contract

- [ ] 8.1 Search `UpdateReturnStatus`, `RETURN_STATUS_REFUNDED`, `SETTLED_OUTSIDE` in `apps`, `edge`, `contexts`, `packages`, `e2e`: only the contract is left
- [ ] 8.2 The deletion as in the design; `buf breaking` with the three named exceptions; `go test ./contracts/...` (contract)

## 9. Proof

- [ ] 9.1 `make check UNIT=order` and `make check UNIT=payment` with no skipped test. They need Docker: run them when the disk has room, and before the merge
- [ ] 9.2 `npm run check` in the three apps and `packages/web`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
- [ ] 9.3 On `dev`: the six features of the table "e2e" and `payment/xu_refunds.feature`, `order/direct_refund.feature`, `payment/psc_commission.feature`, `payment/plp_refund_deduction.feature`
