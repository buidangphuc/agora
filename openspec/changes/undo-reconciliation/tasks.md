Needs `payment-answers-contract`. Runs beside `balanced-ledger` and `order-reads-answers`, before `undo-answers`.

## 1. Rules

- [x] 1.1 Red: `reconcile/money_test.go` with one test for each rule, books written with `books`, then broken by SQL: a missing undo, other parts, an old version, a gap in the chain, a wrong transfer, a wrong batch, a missing compensation, a cash part on an order without xu and voucher, late money after a void, a plain unpaid cancel, a seller who is not at 0, a release on one side only (integration)
- [x] 1.2 `reconcile/money.go`, `store/reconcile.go`; `store/reconcile_snapshot_test.go`; `reconcile/goodwill_share_test.go` moves its cases and goes; `store/undo_agreement_test.go` without the comparison
- [x] 1.3 `sqlguard` over `store/reconcile.go` and `reconcile` (unit)

## 2. Docs and manifests

- [x] 2.1 `docs/runbooks/reconciliation.md` as in the design
- [x] 2.2 `FEATURES.yaml` of `payment`: entries of the rules; entries of tests that go with the commit trailer `Counts-Fall`

## 3. Proof

- [x] 3.1 `go vet ./contexts/payment/...`; `go test ./internal/reconcile/...` and the tests of 1.2 in `store`. No other test of `payment` changes its result
- [x] 3.2 `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
