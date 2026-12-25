## MODIFIED Requirements

### Requirement: Real Revenue Aggregation from order_facts
`AnalyticsQueryService.GetRevenueBreakdown` and `GetSellerFunnel` MUST compute revenue, order and unit metrics from `order_facts_net`, the net view of `order_facts`, without parsing unstructured JSON properties. A figure SHALL count on the day of the sale in Vietnam (`vietnam-business-day`), and `DayRevenue.day` SHALL be that date, so a later cancel or refund lowers the figure of that day. An order without a row in the view SHALL NOT count as an order.

#### Scenario: GetRevenueBreakdown aggregates real revenue from order_facts
- Given multiple order lines in `order_facts` for a seller across several dates
- When `GetRevenueBreakdown` is queried for that seller
- Then top SKUs report accurate `revenue` and `units_sold` calculated as `SUM(line_amount)` and `SUM(quantity)` of the net rows
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/duckdb_test.go` `TestDuckDBRepository_OrderFactsAndFunnel`

#### Scenario: Net order facts: A cancelled order leaves the seller's revenue
- **GIVEN** a seller whose figures read 200000 revenue, 1 unit and 1 order
- **WHEN** a buyer pays an order of 3 units of 200000 and then cancels it
- **THEN** the figures first read 800000, 4 units and 2 orders, and after the cancel 200000, 1 unit and 1 order again
- **VERIFIED BY**: `e2e/tests/e2e/features/analytics/net_order_facts.feature` `Net order facts: A cancelled order leaves the seller's revenue`

#### Scenario: Net order facts: A partial return lowers the revenue and keeps the units
- **GIVEN** a paid order of 2 units of 300000
- **WHEN** a return of 240000, 40 percent of the goods value, is refunded
- **THEN** the seller's revenue reads 360000 with 2 units and 1 order
- **VERIFIED BY**: `e2e/tests/e2e/features/analytics/net_order_facts.feature` `Net order facts: A partial return lowers the revenue and keeps the units`

#### Scenario: Net order facts: The sale day changes at midnight in Vietnam
- **WHEN** a seller has a sale at 2026-09-01T16:59:00Z and another at 2026-09-01T17:00:00Z
- **THEN** `GetRevenueBreakdown` returns 2026-09-01 with the first sale and 2026-09-02 with the second
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestTheSaleDayChangesAtMidnightInVietnam`

#### Scenario: Net order facts: A sale stands under today's date in Vietnam
- **WHEN** a buyer pays an order and the seller opens the revenue by day of the last 7 days
- **THEN** the table has one row, dated on the current day in Vietnam, with the revenue of the order
- **VERIFIED BY**: `e2e/tests/e2e/features/analytics/net_order_facts.feature` `Net order facts: A sale stands under today's date in Vietnam`
