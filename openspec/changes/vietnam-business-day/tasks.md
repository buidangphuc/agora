## 1. e2e

- [x] 1.1 [e2e] capability: order-facts scenario: "Net order facts: A sale stands under today's date in Vietnam"
- [x] 1.2 The forecast, retention and net-sales steps use the Vietnam date

## 2. Shared day

- [x] 2.1 Red tests, then `Day` and `Monday` in `packages/go/pkg/vntime`

## 3. Analytics

- [x] 3.1 Revenue days, in DuckDB and in the memory repository
- [x] 3.2 Cohort days and weeks; the window is moved to its Monday in the query only
- [x] 3.3 Contract comments of `DayRevenue.day` and `RetentionCohort`

## 4. Forecast

- [x] 4.1 `AS_OF` in Vietnam time and sales grouped by Vietnam date

## 5. Engagement

- [x] 5.1 `CheckIn` stores the Vietnam date

## 6. Seller app

- [x] 6.1 Ranges of whole Vietnam days

## 7. Docs and verification

- [x] 7.1 READMEs, the table of days that stay UTC, `FEATURES.yaml`, `BACKLOG.md` without N-24
- [x] 7.2 `openspec validate vietnam-business-day --strict` and `spec_sync.py vietnam-business-day --strict`
- [x] 7.3 Suites of `packages/go`, `contracts`, `analytics`, `forecast`, `engagement` and `apps/seller`
