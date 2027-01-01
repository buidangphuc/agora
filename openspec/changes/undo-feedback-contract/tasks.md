Starts when logistics step L3 is merged into `main`. First of the step: `order-tells-the-stage`, `notices-of-money` and `feedback-in-apps` need it.

## 1. Contract

- [ ] 1.1 Take `origin/main` with L3 into the branch. Compare every number of the design with it and with the open branches of logistics. Copy the present text of L3 into the MODIFIED blocks that `design.md` of each change lists; write the two blocks of `typed-app-values` that the design of this change changes, and name their scenarios in `FEATURES.yaml`
- [ ] 1.2 Red: `contracts/platform/order/v1/undo_stage_contract_test.go`, `contracts/platform/notification/v1/money_notice_contract_test.go`, and the new fields in `undo_contract_test.go`, `goodwill_contract_test.go` (contract)
- [ ] 1.3 `order.proto`, `notification.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [ ] 1.4 `contexts/messaging/notification/internal/store/notice_code_pg_test.go` sets the four new parameters and counts 21; the commit of the contract holds it, or every lane starts with a red suite
- [ ] 1.5 The three RPCs in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`; `go test ./contracts/... ./edge/gateway/... ./contexts/messaging/notification/...` green

## 2. Words

- [ ] 2.1 Red: `views/money.test.ts`, `views/undos.test.ts`, the new sets in `views/labels.test.ts`, every new code in `views/notifications.test.ts` (unit, vitest)
- [ ] 2.2 `views/fill.ts`, `views/money.ts`, `views/undos.ts`, the label sets in Vietnamese and English
- [ ] 2.3 `mapNotification` and its parameters move from `apps/buyer/src/lib/gateway/notification.ts` to `views/notifications.ts`; the buyer app imports it; its contract test moves along
- [ ] 2.4 `noticeMoney` and the special case of code 27 go; `buyerCancelNote` loses the money; their tests of L3 follow

## 3. Proof and docs

- [ ] 3.1 One entry per scenario in `contracts/FEATURES.yaml` and `apps/buyer/FEATURES.yaml`; `contracts/README.md`
- [ ] 3.2 `npm run check` of `packages/web` and of the four apps, because a missing text stops each of them
- [ ] 3.3 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
