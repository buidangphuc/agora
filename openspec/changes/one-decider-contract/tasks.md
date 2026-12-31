## 1. Contract

- [ ] 1.1 Take `origin/main` into the branch and check the numbers of the design again
- [ ] 1.2 Red: `contracts/platform/order/v1/goodwill_contract_test.go` and the additions to `undo_contract_test.go`, `checkout_compat_test.go` and `lifecycle_compat_test.go` (contract)
- [ ] 1.3 `order.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [ ] 1.4 `CreateGoodwillRefund` in `internalRPCs` of `edge/gateway/internal/edge/rpc_classification_test.go`; `go test ./contracts/... ./edge/gateway/...` green; `CreateGoodwillRefund` answers 501 at the gateway (contract)

## 2. What `order` prepares

- [ ] 2.1 Red then green: `undo_id` in `store/order_money_test.go` and `rpc/order_money_test.go`; `store/order_money.go`, `rpc/order_money.go` (integration, unit)
- [ ] 2.2 `internal/events/undo_contract_test.go` with the four golden files (contract)
- [ ] 2.3 `make check UNIT=order` with no skipped test

## 3. Web contract

- [ ] 3.1 Red: `orders.test.ts` walks `ReturnKind` in `RETURN_KIND_TEXT` and maps a return with each kind (unit, vitest)
- [ ] 3.2 `views/orders.ts`: the table, the field and the mapping

## 4. Docs

- [ ] 4.1 Entries in `contracts/FEATURES.yaml` and the `FEATURES.yaml` of `order`, one per scenario, `status: not-testable`, with the tests of the `VERIFIED BY` lines; `contracts/README.md`
- [ ] 4.2 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
