## 1. Contract

- [ ] 1.1 Take `origin/main` with `seller-stock-report` and `cash-sales-in-the-warehouse` into the branch
- [ ] 1.2 Red: the new fields and enums in `stock_report_contract_test.go` (contract); then `analytics.proto`, `make proto`, `buf lint`, `buf breaking`

## 2. Service

- [ ] 2.1 Red: `internal/query/stock_sales_test.go` (integration, DuckDB), INV-1 and INV-2 in `stock_property_test.go` (property)
- [ ] 2.2 `internal/query/stock.go`, `internal/rpc/stock.go` with the refusal of an unknown view (unit)
- [ ] 2.3 Measure the p95 of the proposal and write it in the pull request

## 3. Seller app

- [ ] 3.1 Red: `StockCard.test.tsx` with axe, `domain/stock.test.ts`, one case in `analytics.test.tsx` (component)
- [ ] 3.2 The columns, the second table, the second call

## 4. Proof and documents

- [ ] 4.1 No new e2e scenario: `seller/stock_report.feature` covers the way, the rules are proved below it. Run it and `analytics/net_order_facts` on `dev` after the release
- [ ] 4.2 One entry per scenario in `FEATURES.yaml` of `analytics` and `apps/seller`; both READMEs
- [ ] 4.3 `make check UNIT=contexts/analytics/analytics`, `go test ./contracts/...`, `npm run check` in `apps/seller`, `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
