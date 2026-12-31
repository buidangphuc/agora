Order: 1 to 4 one after another. 5 and 6 can run beside 3 and 4 once 2 is done. 7 last.

## 1. e2e track

- [x] 1.1 Red: `features/order/goodwill_refund.feature` with its steps, the new scenario of `multishop_checkout.feature`, the edits of the table "e2e" in the design; `pytest --collect-only`

## 2. The decision (store)

- [ ] 2.1 Red: rows for a goodwill refund in `store/undo_plan_test.go`: the worked numbers, reserved goods and shipping, all goods undone, vouchers that paid all goods with a goodwill refund before a return and before a cancel (unit)
- [ ] 2.2 Migration `0008_goodwill_refunds` up and down (integration, `store/migration_test.go`)
- [ ] 2.3 Red: `store/goodwill_test.go`, the tests of the `VERIFIED BY` lines (integration, real store)
- [ ] 2.4 `UndoAsk.Goodwill`, `PlanUndo` with `Before`, `RefundGoodwill`, the claim, `store/fake/return.go`; goodwill refunds in `store/undo_property_test.go` in the place of direct refunds (property)
- [ ] 2.5 `store/direct_refund.go`, the branch in `events/payment.go`, `OrderRefundRecorded` and their tests go; `orderColumns` with the sum of the goodwill refunds; `PaymentRefunded` leaves the list of `contexts/ordering/order` in `contracts/event_types_contract_test.go`
- [ ] 2.6 Red: `store/return_reapprove_test.go` and `events/dispute_test.go` with the scenarios of `order-dispute-refund`; then the REJECTED branch of `RuleReturn` (integration)

## 3. Xu and vouchers

- [ ] 3.1 Red: `order/xu_owed_pg_test.go` with "xu of a cancelled paid order come back without `PaymentRefunded`" and a `ReturnXu` that hangs, `store/xu_owed_metrics_test.go` (integration)
- [ ] 3.2 `XuOwed` for every channel, `ListXuOwed`, `ClearXuOwed`, one sweep, the inline calls, the gauge; `infra/observability/tests/test_xu_owed_alert.py` with the new kinds
- [ ] 3.3 Red: `store/voucher_settle_pg_test.go` and `order/platform_release_siblings_test.go`: the cases that expected a lost voucher turn; two cancels at once (integration)
- [ ] 3.4 The CASE, its copy in the fake, the sibling rule, the stop of `settleVouchers`

## 4. Events and RPC

- [ ] 4.1 Red: `events/return_changed_test.go`, `events/undo_progressed_test.go`, `store/returns_closed_pg_test.go` (unit, integration); then the builders, options, `TransitionReturn` with the actor, wiring in `app/app.go`; the golden files of the design, contract
- [ ] 4.2 Red: `rpc/goodwill_test.go` with the attack probes, `rpc/staff_access_test.go` with `payment.refund` (unit)
- [ ] 4.3 `CreateGoodwillRefund`, the audit action in its four places, the five reasons in `rpc/errors.go` and `refusal-reasons.json`
- [ ] 4.4 Red then green: `ListOrderMoney`, the COD flag, `EraseUser`, `OrderReturn.kind` (integration)

## 5. Gateway

- [ ] 5.1 Red: the path in `write_once_test.go`, and `CreateGoodwillRefund` out of `internalRPCs` in `rpc_classification_test.go`; then the forwarder (contract)

## 6. Apps (component tests with an axe check of each changed screen)

- [x] 6.1 admin: red `GoodwillRefundForm.test.tsx`, `goodwillActions.test.ts`, `refusals.contract.test.ts`, the two page tests; then the code (vitest)
- [x] 6.2 seller and buyer: red `SellerReturns.test.tsx`, `OrderDetailView.test.tsx`, `ReturnRequestSection.test.tsx`; then the code (vitest)

## 7. Manifests, docs, proof

- [x] 7.1 `FEATURES.yaml` of `order`, `gateway` and the apps: an entry per scenario of `goodwill-refunds`; changed text and tests of `order.direct-refund-*`, `order.xuh-16`, `order.xuh-17`, the voucher entries and the entries that cite `RefundPaymentForm` or `paymentActions`. Entries that go carry the commit trailer `Counts-Fall`
- [x] 7.2 README of `order` (xu, vouchers, direct refunds, tables, events), `apps/admin/README.md:29`, `edge/gateway/README.md:54`; `plans/logistics/packages.md:52`: the order migration of logistics is number 0009 or later
- [x] 7.3 `make check UNIT=order` and `make check UNIT=gateway` with no skipped test; `npm run check` in the three apps
- [ ] 7.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
