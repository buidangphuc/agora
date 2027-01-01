# Tech design: seller-stock-sales

`W` = `contexts/analytics/analytics/internal`, `S` = `apps/seller/src`. It builds on `seller-stock-report`.

## 1. Architecture and hard constraints

- **Direction / ADR:** the same call and the same card; ADR-0013, FE-0007.
- **Hard constraints (ticked in review):**
  - [ ] HC-1: sales are read from `order_facts_net` only (`TestNoReportReadsTheRawOrderFacts`).
  - [ ] HC-2 (FE-0007): the app computes nothing; it formats what the service sent.

## 2. State and data flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| report, urgent first | `getStockReport(sellerId)` | Server | read at each request |
| report, unsold goods | `getStockReport(sellerId, "unsold")` | Server | read at each request, beside the first |

## 3. Contracts

```proto
enum StockReportView {
  STOCK_REPORT_VIEW_UNSPECIFIED = 0; // as URGENT
  STOCK_REPORT_VIEW_URGENT = 1;      // sold out first, then the lowest stock
  STOCK_REPORT_VIEW_UNSOLD = 2;      // only units with unsold_30d, the highest stock first
}
enum AbcClass {
  ABC_CLASS_UNSPECIFIED = 0; // no revenue in the window
  ABC_CLASS_A = 1;
  ABC_CLASS_B = 2;
  ABC_CLASS_C = 3;
}
// GetStockReportRequest: StockReportView view = 3;
// StockRow: int64 units_30d = 7; int64 revenue_30d = 8; optional double days_of_cover = 9; AbcClass abc_class = 10; bool unsold_30d = 11;
// GetStockReportResponse: int32 unsold_count = 4;
```

The window is the 720 hours of the report. Rules for a unit:

| Value | Rule |
|---|---|
| `units_30d`, `revenue_30d` | sums of `order_facts_net` by the time of the sale; 0 without a row |
| time with stock | the sum of the spells with stock above 0 inside the window |
| `days_of_cover` | stock / (net units since the unit is known, within the window / days with stock). Unset when the stock or the units are 0, or the time with stock is below 7 days |
| `unsold_30d` | stock above 0, known for at least 30 days and `units_30d` 0 |
| `abc_class` | units of the seller by falling revenue, ties by `listing_id`, `variant_id`. A while the units before it have less than 80 percent of the revenue, B below 95, else C. Unset without revenue |

Three faults of the model report are avoided on purpose: it divides by 30 days also for a new or a sold out product, it gives NULL for goods that do not sell, and it ranks over all shops.
The class is made over all published units of the seller, before `limit` and `view`.

## 4. Backend calls and error matrix

- **Calls:** `GetStockReport` twice, side by side; the names for both with one `BatchGetListings`.

| Case | What the user sees | State after |
|---|---|---|
| `invalid_argument` (400), an unknown `view` | the error of that table | unchanged |
| `conflict` (409) | does not occur, a read | unchanged |
| `unavailable` / `internal` (5xx), timeout | the error of the table that failed; the other one stands | unchanged |
| Double submit, late result | N/A, rendered on the server | N/A |

## 5. UI structure and edge cases

| Block | Component from the catalog | Props / data | Behaviour |
|---|---|---|---|
| New columns of the first table | `Table` | | Đã bán 30 ngày, Đủ bán trong, Nhóm doanh thu |
| `days_of_cover` unset | text | | "–" |
| `days_of_cover` set | text | | "khoảng 12 ngày", rounded down; "dưới 1 ngày" below 1 |
| Second table | `Table` with its caption | 20 rows | "Không bán được trong 30 ngày": Sản phẩm, Phân loại, Tồn kho |
| No unsold goods | `Empty` | | "Mọi sản phẩm còn hàng đều có người mua trong 30 ngày qua, hoặc mới đăng bán" |

- **Edge cases:** seven columns scroll inside the card on a phone.
- **Open questions:** none.

## 6. Side effects and rollout

- **Analytics, URL, logging:** none.
- **Flag and fallback:** N/A.

## 7. File impact and testable invariants

- `[MOD]` `contracts/platform/analytics/v1/analytics.proto`, `stock_report_contract_test.go`, `W/query/stock.go`, `W/rpc/stock.go`, `W/query/querytest/memory.go`, `S/features/seller/StockCard.tsx`, `S/features/seller/domain/stock.ts`, `S/lib/gateway/analytics.ts`, the page

- INV-1: the revenue over all units of a seller equals the sum of the days of `GetRevenueBreakdown` for the same window, when every sold unit is still published. Test: `W/query/stock_property_test.go`.
- INV-2: a unit of class B never has more revenue than one of class A. Test: `W/query/stock_property_test.go`.
