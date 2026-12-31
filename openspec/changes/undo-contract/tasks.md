## 1. Contract

- [x] 1.1 Red: `contracts/platform/order/v1/undo_contract_test.go`: names, numbers and types of `UndoDecided`, the five enums, the four RPCs, `RETURN_STATUS_REFUND_DECIDED` and `OrderReturn.money_state`; no request of a decision has an amount (contract)
- [x] 1.2 `order.proto` as in the design; `make proto`; `buf lint`; `buf breaking` without a new exception (contract)
- [x] 1.3 `go test ./contracts/... ./edge/gateway/...` green; the four RPCs answer 501 at the gateway (contract)

## 2. Web contract

- [x] 2.1 Red: `enum-coverage.test.ts` misses the text of `REFUND_DECIDED`; a new test in `orders.test.ts` walks the five cash states in the three tables (unit, vitest)
- [x] 2.2 `views/orders.ts`: the text, the type `CashState` and the three tables

## 3. Docs

- [x] 3.1 Entries in `contracts/FEATURES.yaml` next to the entries of `order.proto`, one per scenario, `status: not-testable` with the tests of the `VERIFIED BY` lines; `contracts/README.md`
- [x] 3.2 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
