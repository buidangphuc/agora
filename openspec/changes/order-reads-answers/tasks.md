Needs `payment-answers-contract`, which also has the golden files `undo_money_*` that the tests read. Runs beside the four changes of `payment`.

## 1. The answer

- [x] 1.1 Red: `store/undo_answer_test.go`, `events/undo_money_test.go` (every value of both enums, old and equal versions, unknown undo) (unit, integration)
- [x] 1.2 Migration `0009_undo_answers` up and down (integration, `store/migration_test.go`)
- [x] 1.3 `ApplyUndoAnswer`, `moneyStateAfter`, the second type in `events/payment.go`, `decided_event` and `next_ask_at` in `decideUndo`; the fake

## 2. Asking again

- [x] 2.1 Red: `order/undo_ask_test.go`, `store/undo_ask_pg_test.go` (times, two replicas, the body equal to the golden files, a CASH_DONE that `payment` never confirmed) (integration)
- [x] 2.2 `AskUndosAgain` in `SweepLifecycle`, `next_ask_at` in `moveCash`, `events/undo_repeated.go`
- [x] 2.3 Red: `rpc/undo_retry_test.go` with the attack probes; then the RPC, the audit action in its four places, `UNDO_NOT_REPEATABLE`
- [x] 2.4 Gateway: red `write_once_test.go`, `policy_test.go`, `rpc_classification_test.go`; then the forwarder (contract)

## 3. Release and cancelled orders

- [x] 3.1 Red: `order/returns_closed_test.go`, `store/returns_closed_pg_test.go`: an unbooked undo, a cancelled order from PENDING, PAID and SHIPPED, open claims and open cash on it, both indexes (integration)
- [x] 3.2 The two statements for a cancelled order, `CloseReturnWindows` with two lists; a test in `contexts/growth/referral` for the event of an order that was never completed
- [x] 3.3 Red then green: `store/cancelled_order_test.go`, `order/cancelled_sweep_test.go`, `events/dispute_test.go`: refund, approve, both sweeps with 101 rows, ruling (integration)

## 4. Bearer and obligations

- [x] 4.1 Red then green: `rpc/goodwill_test.go`, `rpc/goodwill_audit_test.go`, `store/undo_plan_test.go`: AGORA by staff, by a seller, on a cancel
- [x] 4.2 Red then green: `store/user_erasure_test.go`, `rpc/user_obligations_test.go`, `identity` `privacy_deletion_test.go`, buyer `actions.test.ts`
- [x] 4.3 Red then green: `ListOrderMoney` with every undo and the window by `order_undos.updated_at` (`store/order_money_test.go`, `rpc/order_money_test.go`)

## 5. Admin form

- [x] 5.1 Red then green: `GoodwillRefundForm.test.tsx`, `goodwillActions.test.ts`, `refusals.contract.test.ts` (vitest, axe); the e2e pages `src/pages/admin_payments_page.py` and the order page choose a bearer

## 6. Alerts

- [x] 6.1 Red: `infra/observability/tests/test_undo_alerts.py`; `store/undo_metrics_test.go` with the plan of the statement (integration)
- [x] 6.2 Gauge, both rule files, `docs/runbooks/alerts.md` with the case of an undo that is wrong itself

## 7. Manifests, docs, proof

- [x] 7.1 `FEATURES.yaml` of `order`, `gateway`, `identity`, `admin`, `buyer`: one entry per scenario; `contracts/event_types_contract_test.go`: `order` reads `UndoMoneyChanged`
- [x] 7.2 README of `order` (tables, events, release, sweeps) and of the gateway; `plans/logistics/packages.md:213`: 0010 or later
- [x] 7.3 `make check` of `order`, `gateway`, `identity`, `referral`; `npm run check` in the apps
- [x] 7.4 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
