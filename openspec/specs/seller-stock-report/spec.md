# seller-stock-report Specification

## Purpose
Defines the stock report of a seller: what is sold out, since when and for how long, and its card on `/seller/analytics`.

## Requirements

### Requirement: GetStockReport tells the stock of each unit of a seller

`AnalyticsQueryService.GetStockReport` SHALL answer one row per sellable unit of the published listings of the seller, with the stock, the start of the present time out of stock, the time out of stock within the last 720 hours and the time since which the unit is known. A unit SHALL be in the report from its first stock fact in the warehouse on. Time in which the unit was not part of its listing SHALL NOT count as out of stock. It SHALL put units without stock first, the longest sold out before the others, then the units with the lowest stock. It SHALL answer at most `limit` rows, 20 when `limit` is 0, and the counts over all units.

#### Scenario: Stock report: A sold out variant comes first
- **WHEN** a seller has a listing with the variants `v1` at 8 and `v2` at 0 since 5 hours, and a listing without variants at 2
- **THEN** the rows are `v2`, the second listing and `v1`, `out_of_stock_since` of `v2` is 5 hours ago, and the counts are 3 units with 1 out of stock
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestSoldOutUnitsComeFirst`

#### Scenario: Stock report: Time out of stock is cut to the window
- **WHEN** a unit was sold out from 32 to 29 days ago and for 6 hours yesterday
- **THEN** `out_of_stock_time` is 30 hours
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestTimeOutOfStockIsCutToTheWindow`

#### Scenario: Stock report: An edit at zero does not start the time again
- **WHEN** a unit is sold out since 9 hours and the seller changes its title 2 hours ago
- **THEN** `out_of_stock_since` is 9 hours ago and not 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestAnEditAtZeroKeepsTheStart`

#### Scenario: Stock report: A unit that came back counts from its return
- **WHEN** a listing without variants was sold out 20 days ago, had a variant with stock from 19 days to 1 day ago and is sold out without variants since
- **THEN** `out_of_stock_since` is 1 day ago and `out_of_stock_time` is 2 days
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestAUnitThatCameBackCountsFromItsReturn`

#### Scenario: Stock report: Listings that are not published are left out
- **WHEN** a seller has a deleted, a banned and a draft listing with stock facts
- **THEN** none of them is in the rows or in the counts
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestOnlyPublishedListingsAreReported`

#### Scenario: Stock report: The counts go beyond the limit
- **WHEN** a seller with 30 units, 25 of them sold out, asks with `limit` 10
- **THEN** 10 rows come back with the counts 30 and 25
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_test.go` `TestCountsGoBeyondTheLimit`

#### Scenario: Stock report: A wrong limit is refused
- **WHEN** the call has a `limit` of -1 or 101, or an empty `seller_id` from a caller with `insight.view`
- **THEN** it fails with INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/stock_test.go` `TestStockReportRefusesAWrongRequest`

#### Scenario: Stock report: A seller without stock facts gets an empty report
- **WHEN** a seller without a published listing asks
- **THEN** the answer has no rows and both counts are 0, without an error
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/stock_test.go` `TestStockReportOfAnEmptyShop`

### Requirement: The seller sees the stock on the analysis page

`/seller/analytics` SHALL show a card "Tồn kho" with the rows of `GetStockReport` in the order of the service, the name of the listing and of the variant, the stock, since when a unit is sold out and how long it was sold out in the last 30 days. It SHALL say since when a unit is known when that is less than 30 days. For a unit that was sold out at its first known stock it SHALL write "trước" before the time, because it sold out earlier. The card SHALL ask for the seller of the session and for nobody else.

#### Scenario: Stock report: A product that sells out appears on the card
- **GIVEN** a seller with a published listing of stock 1
- **WHEN** a buyer checks out that unit and the seller opens `/seller/analytics`
- **THEN** the card lists the listing first with stock 0 and a time under "Hết hàng từ"
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/stock_report.feature` `Stock report: A product that sells out appears on the card`

#### Scenario: Stock report: The card shows what the service sent
- **WHEN** the report has a unit sold out for 84 hours in the window and one known since 20/12/2026 with 5 hours
- **THEN** the card shows "3 ngày 12 giờ" and "5 giờ (từ 20/12/2026)", and the line "2 trên 2 mặt hàng đang hết hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/StockCard.test.tsx` `shows the time out of stock and since when a unit is known`

#### Scenario: Stock report: A unit first seen without stock sold out earlier
- **WHEN** `out_of_stock_since` of a unit equals its `known_since`
- **THEN** the cell "Hết hàng từ" starts with "trước", and that of a unit which was seen in stock does not
- **VERIFIED BY**: `apps/seller/src/features/seller/StockCard.test.tsx` `a unit first seen without stock sold out earlier`

#### Scenario: Stock report: A failed report leaves the page standing
- **WHEN** `GetStockReport` fails
- **THEN** the card shows "Không tải được dữ liệu tồn kho." with the link "Thử lại", no number, and the other cards render
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` `a failed stock report leaves the other cards`

#### Scenario: Stock report: Names that cannot be read fall back to the id
- **WHEN** the report comes and the call for the names fails
- **THEN** the rows show the listing id with their numbers
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` `stock rows show the listing id when the names fail`

#### Scenario: Stock report: A shop without products sees an empty card
- **WHEN** the report has no units
- **THEN** the card shows "Chưa có sản phẩm đang bán" and no table
- **VERIFIED BY**: `apps/seller/src/features/seller/StockCard.test.tsx` `says that nothing is on sale`

#### Scenario: Stock report: The seller of the session is asked for
- **WHEN** the page is opened with `?seller_id=other`
- **THEN** the request carries the id of the session and not `other`
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` `asks for the stock of the session's seller only`
