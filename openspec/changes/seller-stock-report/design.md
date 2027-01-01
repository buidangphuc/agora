# Tech design: seller-stock-report

`W` = `contexts/analytics/analytics/internal`, `S` = `apps/seller/src`.

## 1. Architecture and hard constraints

- **Direction / ADR:** the read model of `analytics` answers, the page reads on the server; ADR-0013, FE-0007, FE-0010.
- **Hard constraints (ticked in review):**
  - [ ] HC-1 (FE-0007): `page.tsx` loads, `StockCard.tsx` renders from props, the words of a duration are a pure function in `domain/`.
  - [ ] HC-2 (FE-0010): only server code reaches the gateway.
  - [ ] HC-3 (AGENTS.md section 3): the gateway forwards and decides nothing.
  - [ ] HC-4 (`plans/warehouse-stock`): nothing under `packages/web` and nothing of the seller shell changes, because step M5 owns them now.

## 2. State and data flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| stock report | `getStockReport` in `S/lib/gateway/analytics.ts`, read in the page | Server | read at each request (`force-dynamic`) |
| names of the listings | `getListings` in `S/lib/gateway/listings.ts`, read in the page after the report | Server | the same |

The report does not depend on `?range=`; the card says "30 ngày qua".

## 3. Contracts

```proto
// Stock per sellable unit of a seller's published listings: the variants of a listing, or the listing itself.
rpc GetStockReport(GetStockReportRequest) returns (GetStockReportResponse);

message GetStockReportRequest {
  string seller_id = 1;
  int32 limit = 2; // 1 to 100; 0 = 20; anything else is INVALID_ARGUMENT
}

message StockRow {
  string listing_id = 1;
  string variant_id = 2; // empty for a listing without variants
  int32 stock = 3;       // what can be sold now; units held by a checkout are not in it
  google.protobuf.Timestamp out_of_stock_since = 4; // unset while there is stock
  google.protobuf.Duration out_of_stock_time = 5;   // within the last 30 times 24 hours
  google.protobuf.Timestamp known_since = 6;        // the first stock known; later than the window for a new unit
}

message GetStockReportResponse {
  repeated StockRow rows = 1;
  int32 unit_count = 2;         // all units, also those beyond limit
  int32 out_of_stock_count = 3;
}
```

Order of the rows: sold out first and among them the longest sold out first; then the lowest stock; then `listing_id`, `variant_id`.

```ts
export interface ViewStockRow {
  listingId: string;
  variantId: string;
  stock: number;
  outOfStockSince: string | null;
  outOfStockHours: number;
  knownSince: string;
}
export interface ViewStockReport { rows: ViewStockRow[]; unitCount: number; outOfStockCount: number }
export interface StockItem extends ViewStockRow { title: string; variantName: string }
export function StockCard(props: { report: { items: StockItem[]; unitCount: number; outOfStockCount: number } | null; retryHref: string }): JSX.Element;
export function outOfStockText(hours: number): string; // "0 giờ", "5 giờ", "3 ngày 12 giờ"
```

**The query.** `stock_current` joined with `listing_sellers` on the seller and the status LISTING_STATUS_PUBLISHED. `out_of_stock_since` is the start of the unbroken run of zero facts that ends now: an edit that leaves the stock at 0 does not start it again. It is read from `stock_facts`, because two facts of one moment are told apart by their event id, which `stock_spells` does not show. `out_of_stock_time` is the sum over `stock_spells` with stock 0, each cut to [now - 720 h, now]. `now` comes from the clock of the handler, so a test can set it.

## 4. Backend calls and error matrix

- **Calls:** `AnalyticsQueryService.GetStockReport`, then `ListingService.BatchGetListings` for the ids of the rows.

| Case | What the user sees | State after |
|---|---|---|
| `invalid_argument` (400) | the error of the card with "Thử lại" | unchanged |
| `conflict` (409) | does not occur, the call is a read | unchanged |
| `unavailable` / `internal` (5xx) | the error of the card, the rest of the page stands | unchanged |
| Timeout or dropped connection | the same | unchanged |
| The names cannot be read | the rows with the listing id instead of the name | unchanged |
| Double submit | N/A, no form | N/A |
| Result arrives after the user moved on | N/A, rendered on the server | N/A |

## 5. UI structure and edge cases

| Block | Component from the catalog | Props / data | Behaviour |
|---|---|---|---|
| Card "Tồn kho" after "SKU doanh thu cao nhất" | `Card`, `Table` | 20 rows | columns Sản phẩm, Phân loại, Tồn kho, Hết hàng từ, Hết hàng trong 30 ngày qua |
| Line above the table | text | the two counts | "3 trên 48 mặt hàng đang hết hàng" |
| A unit known for less than 30 days | text in the last column | `knownSince` | "5 giờ (từ 20/12/2026)" |
| More than 20 units | - | the two counts | the card shows the first 20; the counts name all |
| A unit first seen with stock 0 | text in "Hết hàng từ" | `outOfStockSince` = `knownSince` | "trước 13:00:00 1/1/2027" |
| No unit | `Empty` | `unitCount` 0 | "Chưa có sản phẩm đang bán" |
| Failed call | `Alert` | `report` null | "Không tải được dữ liệu tồn kho." with "Thử lại" |

- **Edge cases:** below 375 px the table scrolls inside the card as the others do; a long name wraps; a unit without a variant has "–" under Phân loại.
- **Open questions:** none.

## 6. Side effects and rollout

- **Analytics, URL, logging:** none. No id in a log.
- **Flag and fallback:** N/A.

## 7. File impact and testable invariants

- `[MOD]` `contracts/platform/analytics/v1/analytics.proto`; `[NEW]` `contracts/platform/analytics/v1/stock_report_contract_test.go`
- `[NEW]` `W/query/stock.go`, `W/rpc/stock.go`; `[MOD]` `W/query/repository.go`, `W/query/querytest/memory.go`
- `[MOD]` `edge/gateway/internal/edge/analytics.go`, `write_once_test.go` (one line)
- `[NEW]` `S/features/seller/StockCard.tsx`, `S/features/seller/domain/stock.ts`; `[MOD]` `AnalyticsView.tsx`, `S/lib/gateway/analytics.ts`, `S/app/seller/analytics/page.tsx`

- INV-1: the time out of stock is between 0 and 720 hours and never more than the time since `known_since`. Test: `W/query/stock_property_test.go`.
- INV-2: the order of arrival of the events does not change the report. Test: `W/query/stock_property_test.go`.
