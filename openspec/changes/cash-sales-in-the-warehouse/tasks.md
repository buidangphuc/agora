## 1. After `order-tells-the-stage` of M5 is on `main`

- [ ] 1.1 Take `origin/main` into the branch. Compare the MODIFIED block with `openspec/specs/order-facts` and with the archived delta of M5; copy the newer text and put the two changed lines on it again. Check that `UndoDecided` 40 and `OrderCompleted` 12 to 16 are free, and that package R1 of logistics has no open branch on `order.proto`
- [ ] 1.2 Red: the new fields in `lifecycle_compat_test.go` and `undo_contract_test.go` (contract)
- [ ] 1.3 `order.proto`, `make proto`, `buf lint`, `buf breaking`; the tests that read `contracts/testdata/undo-series.json` stay green without a change

## 2. order

- [ ] 2.1 Red: `events/completed_contract_test.go` (unit), `store/cash_sale_pg_test.go` with the race (integration)
- [ ] 2.2 `events/order_completed.go`, `cash_sale_at` in `events/undo.go`, `goods_closed` in `writeCompleted`

## 3. analytics (can be written before task 1 on the branch of M5)

- [ ] 3.1 Red: `events/cash_facts_test.go` with the property over splits (unit, property); two cases in `warehouse/duckdb/order_facts_net_test.go` (integration)
- [ ] 3.2 The completion in `OrderFactsFromEnvelope`, the sale time in `undoFacts`
- [ ] 3.3 Red then green: the days of `GetRevenueBreakdown`, its best sellers and `GetPlatformOrderSummary` add up to the same sum over online and cash sales (`internal/query/revenue_property_test.go`); more than ten units need a `topN` that covers them

- [ ] 3.4 Red then green: `placed_at` in the contract, `order` and `analytics`; the column, the view, the export schema; attribution and experiments by `ordered_at`
- [ ] 3.5 Red then green: `user_activity@v4` with its lock entry, the missing column, the consent cut; the name in `recsys`

## 4. e2e

- [ ] 4.1 The cash scenario in `analytics/net_order_facts.feature`; data and delivery through the API. A lower test would miss the way from the receipt over `order.events` to the figures
- [ ] 4.2 On `dev`, when no other session releases: `analytics/net_order_facts`, `order/cod_refund_claims`, `seller/seller_cockpit`

## 5. Proof and documents

- [ ] 5.1 One entry per scenario in `FEATURES.yaml` of `order` and `analytics`; the two changed entries
- [ ] 5.2 README of `analytics`: the known gap about orders paid on delivery goes; README of `order`; `docs/architecture/DATA_ARCHITECTURE.md`; ADR-0013 gets a line that a cash order is a sale at its completion
- [ ] 5.3 `make check` of `order` and `analytics`, `go test ./contracts/...`, the tests of `forecast` and `featurestore` that read `order_facts`, `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`
