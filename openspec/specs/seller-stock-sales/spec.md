# seller-stock-sales Specification

## Purpose
Defines the sales beside the stock: days of cover, the revenue class of a unit, and the goods that nobody buys.

## Requirements

### Requirement: The stock report tells the sales of each unit

`GetStockReport` SHALL give for each unit the net units and the net revenue of the last 720 hours, online and cash sales together, and the days that its stock lasts at the pace of the days on which it had stock. For this pace only sales since the unit is known SHALL count. It SHALL leave the days of cover unset when the stock or the units sold are 0, or when the unit had stock for less than 7 days in the window.

#### Scenario: Stock sales: Days without stock do not slow the pace
- **WHEN** a unit has stock 20, sold 40 units in the window and was sold out for 10 of the 30 days
- **THEN** `days_of_cover` is 10 and not 15
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestDaysWithoutStockDoNotSlowThePace`

#### Scenario: Stock sales: A new product is judged by its own days
- **WHEN** a unit is known for 10 days, had stock all the time, sold 20 units and has stock 30
- **THEN** `days_of_cover` is 15
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestANewUnitIsJudgedByItsOwnDays`

#### Scenario: Stock sales: Sales before the stock was known do not raise the pace
- **WHEN** a unit is known for 10 days with stock all the time, sold 20 units in them and 40 in the 20 days before, and has stock 30
- **THEN** `units_30d` is 60 and `days_of_cover` is 15
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestSalesBeforeTheStockWasKnownDoNotRaiseThePace`

#### Scenario: Stock sales: Too little time gives no days of cover
- **WHEN** a unit had stock for 6 days, or sold nothing, or has stock 0
- **THEN** `days_of_cover` is not set in any of the three cases
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestDaysOfCoverNeedEnoughData`

#### Scenario: Stock sales: Cancelled sales do not count
- **WHEN** a unit sold 5 units in the window and the order of 3 of them was cancelled
- **THEN** `units_30d` is 2 and `revenue_30d` is the value of 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestStockSalesAreNet`

### Requirement: Units are classed by their part of the revenue of the seller

`GetStockReport` SHALL give the class A to the units that bring the first 80 percent of the revenue of the seller in the window, B up to 95 percent and C to the rest. A unit SHALL belong to the class in which its own revenue starts. A unit without revenue SHALL have no class. Goods of other sellers SHALL NOT count.

#### Scenario: Stock sales: The best unit is always A
- **WHEN** a seller has one unit with 90 percent of the revenue, one with 7 and one with 3, and one without a sale
- **THEN** their classes are A, B, C and none
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestAUnitHasTheClassInWhichItsRevenueStarts`

#### Scenario: Stock sales: Another seller does not change the class
- **WHEN** another seller sells a hundred times more
- **THEN** the classes of the first seller do not change
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestClassesCompareOneSellerOnly`

### Requirement: The report finds goods that nobody buys

A unit SHALL be unsold when it has stock, is known for at least 30 days and has no net sale in the window. With the view UNSOLD `GetStockReport` SHALL answer only these units, the highest stock first, and `unsold_count` SHALL count all of them in every view.

#### Scenario: Stock sales: Unsold goods are listed by stock
- **WHEN** a seller has two unsold units with stock 5 and 80, one that sold yesterday and one that is known for 12 days without a sale
- **THEN** the view UNSOLD has the unit with 80 and then that with 5, and `unsold_count` is 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/stock_sales_test.go` `TestUnsoldGoodsAreListedByStock`

#### Scenario: Stock sales: An unknown view is refused
- **WHEN** the call has a `view` that the contract does not know
- **THEN** it fails with INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/stock_test.go` `TestStockReportRefusesAnUnknownView`

### Requirement: The stock card shows what sells and what does not

The card "Tồn kho" SHALL show the units sold in 30 days, the days that the stock lasts and the class of the revenue beside the stock, and a second table with the unsold goods. A value that the service did not set SHALL be shown as "–". The card SHALL say that a cash order counts when it is completed.

#### Scenario: Stock sales: The card shows the days that the stock lasts
- **WHEN** the report has the days of cover 12.8, 0.4 and none
- **THEN** the card shows "khoảng 12 ngày", "dưới 1 ngày" and "–"
- **VERIFIED BY**: `apps/seller/src/features/seller/StockCard.test.tsx` `shows the days that the stock lasts`

#### Scenario: Stock sales: The card says when a cash order counts
- **WHEN** the card shows a report with units, and in another case a failed report
- **THEN** the first has the line "Đơn COD được tính khi hoàn tất.", and the second does not
- **VERIFIED BY**: `apps/seller/src/features/seller/StockCard.test.tsx` `says when a cash order counts`

#### Scenario: Stock sales: One failed table leaves the other
- **WHEN** the call for the unsold goods fails and the first one answers
- **THEN** the first table stands, and the second shows its error with "Thử lại" and no number
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` `a failed list of unsold goods leaves the stock table`
