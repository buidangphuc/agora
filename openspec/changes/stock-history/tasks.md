## 1. Code (`contexts/analytics/analytics`)

- [x] 1.1 Take `origin/main` into the branch; check that `internal/events/{listing,handlers}.go` are still free of other open work
- [x] 1.2 Red: `internal/events/stock_test.go` over both events, the delete, the negative stock and the failed write (unit)
- [x] 1.3 `internal/events/stock.go`, `internal/warehouse/stock.go`, the second write in `NewListingHandler`, the seam in `internal/app/seams.go`
- [x] 1.4 Red: `internal/warehouse/duckdb/stock_test.go` over redelivery, late events, removed and new variants and spells (integration, DuckDB)
- [x] 1.5 `internal/warehouse/duckdb/stock.go`; the table and the views in `schemaSteps`, `testdata/views.sql`
- [x] 1.6 Red then green: `TestListingReplay_FillsStockFactsOnce` (integration, Kafka)

## 2. Proof and documents

- [x] 2.1 One entry per scenario in `contexts/analytics/analytics/FEATURES.yaml`, all `not-testable` with their test; no e2e scenario, because nobody can see the table yet
- [x] 2.2 README of `analytics` (events, table, views, replay); `AGENTS.md` names the topic already and does not change
- [x] 2.3 `make check UNIT=contexts/analytics/analytics`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 3. After the release on `dev`

- [ ] 3.1 Run `server resend` of `listing` once and compare `stock_current` of three listings with their product pages
