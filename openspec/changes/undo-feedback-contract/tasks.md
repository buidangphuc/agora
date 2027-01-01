Stands on `main` at `8a8abd10d`. First of the step: `order-tells-the-stage`, `notices-of-money` and `feedback-in-apps` need it.

## 1. Contract

- [x] 1.1 Compare numbers, lines and every block of the deltas with `main` after L3, L5 and L6; write the two blocks of `typed-app-values`. Done 2027-01-01 at `8a8abd10d`; compare again only when `main` moved in `contracts/platform/{order,notification}`, `openspec/specs` or the migrations
- [ ] 1.2 Red: `contracts/platform/order/v1/undo_stage_contract_test.go`, `contracts/platform/notification/v1/money_notice_contract_test.go`, and the new fields in `undo_contract_test.go`, `goodwill_contract_test.go` (contract)
- [ ] 1.3 `order.proto`, `notification.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [ ] 1.4 `contexts/messaging/notification/internal/store/notice_code_pg_test.go` sets the four new parameters and counts 21; the commit of the contract holds it, or every lane starts with a red suite
- [ ] 1.5 The three RPCs in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`; `go test ./contracts/... ./edge/gateway/... ./contexts/messaging/notification/...` green

## 2. Words

- [ ] 2.1 Red: `views/money.test.ts`, `views/undos.test.ts`, the new sets in `views/labels.test.ts`, every new code in `views/notifications.test.ts` (unit, vitest)
- [ ] 2.2 `views/fill.ts`, `views/money.ts`, `views/undos.ts`, the label sets in Vietnamese and English
- [ ] 2.3 `mapNotification` and its parameters move from `apps/buyer/src/lib/gateway/notification.ts` to `views/notifications.ts`; the buyer app imports it; its contract test moves along
- [ ] 2.4 `noticeMoney`, `moneyText` and the special case of code 27 go; `buyerCancelNote` loses the money; their tests of L3 follow. Its two callers (`orderDetail.ts`, the pay page) still compile

## 3. Proof and docs

- [ ] 3.1 One entry per scenario in `contracts/FEATURES.yaml` and `apps/buyer/FEATURES.yaml`, also for the two blocks of `typed-app-values`; `contracts/README.md`
- [ ] 3.2 `npm run check` of `packages/web` and of the four apps, because a missing text stops each of them
- [ ] 3.3 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
