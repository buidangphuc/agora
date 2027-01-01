## 1. Contract

- [x] 1.1 Take `origin/main` with `stock-history` into the branch
- [x] 1.2 Red: `contracts/platform/analytics/v1/stock_report_contract_test.go` (contract)
- [x] 1.3 `analytics.proto`; `make proto`; `buf lint`; `buf breaking`

## 2. Service and gateway

- [x] 2.1 Red: `internal/query/stock_test.go` on DuckDB (integration) and `stock_property_test.go` for INV-1 and INV-2 (property)
- [x] 2.2 `internal/query/stock.go`, the method in `repository.go` and in `querytest/memory.go`
- [x] 2.3 Red then green: `internal/rpc/stock_test.go` with the access cases (unit), `internal/rpc/stock.go`
- [x] 2.4 The forwarder in `edge/gateway/internal/edge/analytics.go`; one line in the block of `analytics` of `write_once_test.go` (contract). On a conflict with M5 keep both sides
- [x] 2.5 Measure the p95 of the proposal with 1,000 units and 100,000 facts and write it in the pull request: 228 ms over 30 calls with 500,000 facts of five sellers (`BenchmarkStockReport`, 2027-01-01)

## 3. Seller app

- [x] 3.1 Red: `StockCard.test.tsx` with axe, `domain/stock.test.ts`, `analytics.contract.test.ts`, three cases in `analytics.test.tsx` (component)
- [x] 3.2 `StockCard.tsx`, `domain/stock.ts`, `getStockReport`, the page and `AnalyticsView.tsx`

## 4. e2e

- [x] 4.1 `e2e/tests/e2e/features/seller/stock_report.feature` with one scenario; data through the API. A lower test would miss the way from the checkout over `listing.events` to the page
- [ ] 4.2 On `dev`, when no other session releases: this feature and `seller/seller_cockpit`

## 5. Proof and documents

- [x] 5.1 One entry per scenario in `FEATURES.yaml` of `analytics` and `apps/seller`; README of `analytics`. The READMEs of the gateway and of the seller app name the service and the page already and do not change
- [x] 5.2 `make check` of `analytics` and `edge/gateway`, `go test ./contracts/...`, `npm run check` in `apps/seller`, `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
