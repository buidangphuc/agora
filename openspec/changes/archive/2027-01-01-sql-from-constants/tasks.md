## 1. Guard

- [x] 1.1 Red: `sqlguard` finds a typed value beside a parameter; guard tests of `order`, `audit`, `shop`, `notification` (unit)
- [x] 1.2 `sqlguard` reads a parameter

## 2. `order`

- [x] 2.1 `sql_codes.go` and the statements built from the constants or passed as parameters
- [x] 2.2 `index_plan_pg_test.go` over the statements that keep a literal (integration)

## 3. `promotion`

- [x] 3.1 Red then green: migration `0005_drop_plan_features` (integration)

## 4. Docs and proof

- [x] 4.1 `packages/go/README.md`, README of `promotion`, `FEATURES.yaml` of `order` and `promotion`
- [x] 4.2 `make check` of `order`, `promotion`, `audit`, `shop`, `notification`; `tools/ci/parts.py repo`
