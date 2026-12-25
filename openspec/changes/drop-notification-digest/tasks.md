## 1. Tests first

- [x] 1.1 e2e: the erasure scenario stores and compares the type switches only
- [x] 1.2 Red tests: contract reservation, prefs, store with the migration, consumers, and the form of the buyer app

## 2. Implementation

- [x] 2.1 Contract: remove the field and the enum, reserve number 2 and the name, except the one file in `contracts/buf.yaml`
- [x] 2.2 `notification`: remove the digest code, migration `0004`, README
- [x] 2.3 Buyer app: remove the select and the parameter

## 3. Verification

- [x] 3.1 The proto job is green, and a scratch deletion in another proto file fails it
- [x] 3.2 Go tests of `notification`, `go build` of `gateway`, Vitest of the notification files, `tsc` and lint
