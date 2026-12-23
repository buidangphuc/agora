## 1. Code track (order)

- [x] 1.1 Red tests: `voucher_code` through the CreateOrder RPC (platform split, shop code refused, lost reply)
- [x] 1.2 Route `voucher_code` through the platform slot; remove the first-group redemption
- [x] 1.3 Red tests: crash after the flash commit, failed release during compensation
- [x] 1.4 Migration 0029, record and clear flash holds on the saga, release them in the sweep
- [x] 1.5 Red tests: failed release during cancel, crash between claim and release
- [x] 1.6 Migrations 0030 and 0031, mark at the claim, settle in the sweep
- [x] 1.7 README and FEATURES.yaml
- [x] 1.8 Red tests: a retry while a flash or voucher release is owed, concurrent retries with the sweep
- [x] 1.9 Free the key of a failed attempt once its owed holds are recorded
- [x] 1.10 Red tests: one batch per tick, stop on a transport failure, mark only orders with a flash hold
- [x] 1.11 Migration 0033 and the flash release sweep as its own component

## 2. Verification

- [x] 2.1 `gofmt`, `go vet ./...` and `go test ./...` green in `order`
- [x] 2.2 `openspec validate order-hold-recovery --strict` and `spec_sync.py order-hold-recovery --strict`
- [x] 2.3 e2e green in the full run at the end of the agora next plan (2026-12-23, full run of track D)
