# order-facts Specification

## Purpose
Defines how paid orders reach analytics: `order` publishes settlement events through an outbox, `analytics` ingests them into order_facts (with the buyer), and revenue figures are aggregated from those facts.

## Requirements

### Requirement: Transactional Outbox for Order Settlement
When an order transitions to `PAID`, `order` MUST atomically persist an outbox event containing the order's line items and monetary details in the same database transaction.

#### Scenario: Order settlement commits an outbox event atomically
- Given an order in `PENDING` status with line items
- When the order transitions to `PAID`
- Then an outbox event is stored in `order_outbox_events` with status `pending` and the exact line item quantities and prices
- **VERIFIED BY**: `contexts/ordering/order/internal/store/outbox_v1_pg_test.go` `TestPaidTransitionWritesOutboxRow`, `contexts/ordering/order/internal/events/envelope_test.go` `TestPaidEnvelopeMatchesContract`

### Requirement: Order Events Publishing to Kafka
A background relayer in `order` MUST read pending outbox events, produce them to the `order.events` Kafka topic wrapped in `platform.events.v1.EventEnvelope`, and update outbox status to `published`.

#### Scenario: Relayer publishes pending order events to Kafka
- Given pending records in `order_outbox_events`
- When the outbox relayer runs a sweep
- Then events are published to `order.events` partitioned by `order_id`
- And the outbox records are marked `published` with a `published_at` timestamp
- **VERIFIED BY**: `contexts/ordering/order/internal/events/relayer_test.go` `TestRelayerPublishesWithinPollInterval`

### Requirement: Analytics Ingestion into order_facts
`analytics` MUST consume `order.events`, unpack line items, and append them into the columnar `order_facts` warehouse table with deduplication support.

#### Scenario: Consuming an order paid event appends rows to order_facts
- Given an `OrderPaidEvent` on Kafka topic `order.events` with multiple line items
- When `analytics` processes the message
- Then one row per line item is inserted into `order_facts` with matching `seller_id`, `listing_id`, `quantity`, and `unit_price`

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

### Requirement: Order facts record the buyer

Each `order_facts` row SHALL carry `buyer_id`, the `buyer_id` of the event the row came from (`OrderPaidEvent`, `OrderCompleted` or `UndoDecided`), which is the
buyer's user id. All rows of one order SHALL carry the same `buyer_id`. An event with an empty `buyer_id` SHALL be stored
with a NULL `buyer_id`; rows ingested before the column existed SHALL stay in the table with a NULL `buyer_id`. The
Parquet export `order_facts.parquet` SHALL contain the `buyer_id` column.

#### Scenario: A paid order's lines carry the buyer

- **WHEN** a buyer pays an order with two lines of different listings and the next export cycle completes
- **THEN** `order_facts.parquet` on the analytics volume has two rows for that order, each with `buyer_id` equal to
  that buyer's user id
- **VERIFIED BY**: `contexts/ordering/order/internal/events/envelope_test.go` `TestPaidEnvelopeMatchesContract`; `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsFromEnvelope`; `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestOrderFactsParquetExportHasBuyerColumn`

### Requirement: Cancel and refund events name the sale they correct

`order` SHALL write into `UndoDecided` the lines of the order, in the form of `OrderPaidEvent`, the paid time of the order when it was paid online, the goods paid and the goods and the shipping undone after it. `OrderCancelled` SHALL carry the lines and the paid time too, as the fact about the order. The values SHALL be read under the order row lock, so concurrent undos of one order carry different sums.

#### Scenario: Net order facts: A cancelled paid order names its lines and its sale time
- **WHEN** a paid order with two lines is cancelled
- **THEN** its `UndoDecided` and its `OrderCancelled` row carry both lines with seller, listing, variant, quantity and unit price, and `sale_paid_at` and `paid_at` equal the paid time and not the cancel time
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledPaidOrderNamesItsLinesAndSaleTime`

#### Scenario: Net order facts: An order cancelled without a payment has no sale time
- **WHEN** an unpaid order is cancelled
- **THEN** its `OrderCancelled` row has `previous_status` PENDING, and the paid time is set in neither event
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledUnpaidOrderHasNoSaleTime`

#### Scenario: Net order facts: Two returns of one order carry the running refund
- **GIVEN** a paid order of 535000 with 35000 shipping and two approved returns of 200000 and 300000
- **WHEN** both are refunded, one after the other
- **THEN** the undos carry `goods_paid` 500000, `goods_undone` 200000 and then 500000, the lines and the paid time of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestRefundedReturnsCarryTheRunningRefund`

#### Scenario: Net order facts: Concurrent refunds never carry the same sum
- **WHEN** two approved returns of 200000 and 300000 of one order are refunded at the same time
- **THEN** one undo has a `goods_undone` of its own amount and the other one of 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestConcurrentRefundsCarryDifferentSums`

### Requirement: Reports read net sales from one view

The warehouse SHALL hold a view `order_facts_net` with one row per order, listing and variant: the sums of `quantity` and
`line_amount`, the sale time, the buyer and the seller. A group SHALL be in the view only when its quantity or its amount is above 0. Every
report query of `analytics` SHALL read order lines from this view; only the Parquet export SHALL read the raw rows.

#### Scenario: Net order facts: A fully cancelled order has no net row
- **WHEN** the lines of an order have a PAID and a CANCELLED row
- **THEN** the view has no row for that order
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestNetViewDropsAFullyCancelledOrder`

#### Scenario: Net order facts: A partial refund keeps the units and lowers the amount
- **WHEN** 40 percent of the goods value of an order is refunded
- **THEN** its net rows keep the sold quantity and hold 60 percent of the line value
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestNetViewKeepsUnitsOfAPartialRefund`

#### Scenario: Net order facts: A correction without its sale has no net row
- **WHEN** the warehouse holds a CANCELLED row of an order and no PAID row
- **THEN** the view has no row for that order, and after the PAID row arrives it still has none
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestNetViewHidesACorrectionWithoutItsSale`

#### Scenario: Net order facts: No report query reads the raw facts
- **WHEN** the sources of the report queries are scanned
- **THEN** none names the table `order_facts`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestNoReportReadsTheRawOrderFacts`

#### Scenario: Net order facts: A cancelled purchase is not credited to a click
- **GIVEN** a click on a recommended listing and an order of it paid within the attribution window
- **WHEN** the order is cancelled
- **THEN** the purchase count of that placement no longer includes it, and a line with a refund is still counted once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestCancelledPurchaseIsNotCreditedToAClick`

### Requirement: Each undo of an online sale is a set of compensating facts

`analytics` SHALL append rows to `order_facts` for `UndoDecided` and for no other event that takes a sale back, and SHALL NOT change an earlier row. Every
row SHALL carry `line_amount` and `recorded_at` (the event time). A PAID row has `line_amount` = `quantity * unit_price`. A
correction row SHALL carry the sale time as `occurred_at`, the buyer and seller of the event, and an event id
`<envelope id>-<line index>`. Its status SHALL be `CANCELLED` for a cancel and `REFUNDED` for a return and a goodwill refund.
- The sale time is `sale_paid_at`, and `cash_sale_at` for an order that was not paid online. An event with neither (an unpaid cancel, an undo of a cash order before its completion) gives no row and is no failure.
- With `goods_paid` above 0, `line_amount` = -(target(`goods_undone`) - target(`goods_undone` - `goods_value`)), where
  target(x) = floor(line value * x / `goods_paid`). The quantity is reversed only by the event whose sum reaches `goods_paid`.
- With `goods_paid` 0 (vouchers paid all goods) the whole line and its quantity are reversed once, by the event that has `closes_goods`.
  `analytics` SHALL NOT find it out from amounts or from `all_goods_undone`. Every other event of such an order gives no row, a goodwill refund of its whole shipping included.
- A line whose amount and quantity do not change gets no row, so an undo of shipping corrects nothing.
- An event with a sale but without lines is skipped with a warning and counted as a decode failure. One whose `goods_undone` is below its `goods_value` or
  above `goods_paid` is a decode failure.

#### Scenario: Net order facts: A cancel appends the negative of the sale
- **WHEN** `analytics` reads an `UndoDecided` of kind CANCEL with a sale time and two lines that takes back all goods
- **THEN** it appends two `CANCELLED` rows with the negative quantity and line value, dated on the sale and recorded at the cancel
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCancelAppendsTheNegativeOfTheSale`

#### Scenario: Net order facts: A cancel of an unpaid order appends nothing
- **WHEN** `analytics` reads the undo of an unpaid cancel, and of a return and a goodwill refund of a cash order that is not completed
- **THEN** no row is written and no decode failure is counted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCancelOfAnUnpaidOrderAppendsNothing`, `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestAnUndoWithoutAnOnlineSaleCorrectsNothing`

#### Scenario: Net order facts: Any split of refunds sums to the line value
- **WHEN** the goods of an order are undone in any mix of returns, goodwill refunds and a last cancel whose events arrive in any order
- **THEN** the correction rows of each line sum to exactly the negative line value and the negative quantity
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestAnySplitOfRefundsSumsToTheLineValue`

#### Scenario: Net order facts: The older events correct nothing
- **WHEN** `analytics` reads `OrderCancelled` of a paid order beside its `UndoDecided`
- **THEN** only the rows of the undo exist
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestOnlyTheUndoCorrectsASale`

#### Scenario: Net order facts: Goods that vouchers paid leave the sale once
- **WHEN** an order with `goods_paid` 0 and a shipping of 30000 gets a goodwill refund of 10000, then a return of the rest that has `closes_goods`, and an order of value 0 is cancelled with `closes_goods`
- **THEN** the first event gives no row, the second reverses every line with its quantity, a later undo of the order gives no row, the cancel reverses the lines of the other order, and nothing is divided by 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestGoodsPaidByVouchersLeaveTheSaleOnce`

#### Scenario: Net order facts: Goods that the buyer keeps stay sold
- **WHEN** an order with `goods_paid` 0 and a shipping of 30000 gets a goodwill refund of 30000 without `closes_goods`
- **THEN** no row is written and the net sale keeps its lines and quantities
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestAGoodwillRefundKeepsGoodsThatVouchersPaid`

#### Scenario: Net order facts: Goods of a shop voucher leave with a late cancel
- **WHEN** an order with `goods_paid` 0, a shipping of 30000 and no platform voucher gets a goodwill refund of 30000 and is then cancelled because its parcel was lost, and in another case a cancel has `all_goods_undone` without `closes_goods`
- **THEN** the cancel of the first reverses every line with its quantity once, and the second gives no row
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestGoodsOfAShopVoucherLeaveWithALateCancel`

#### Scenario: Net order facts: A refund of shipping corrects nothing
- **WHEN** an undo has a `goods_value` of 0 and a `shipping_value` of 35000
- **THEN** no row is written and no decode failure is counted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestAnUndoOfShippingCorrectsNothing`

#### Scenario: Net order facts: A redelivered correction adds nothing
- **WHEN** the same `UndoDecided` records of a cancel and of a return are consumed twice
- **THEN** `order_facts` holds each correction row once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestRedeliveredCorrectionAddsNothing`

#### Scenario: Net order facts: An event with impossible sums is refused
- **WHEN** an `UndoDecided` with a sale time has `goods_undone` below its `goods_value`, or above `goods_paid`
- **THEN** it fails to decode and no row is written
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/undo_facts_test.go` `TestAnUndoWithImpossibleSumsIsADecodeFailure`

#### Scenario: Net order facts: A correction event without lines is skipped and counted
- **WHEN** an `UndoDecided` with a sale time carries no line
- **THEN** no row is written, a warning without raw ids is logged and the decode failure counter grows by 1
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCorrectionWithoutLinesIsSkippedAndCounted`

#### Scenario: Net order facts: A correction for an erased buyer keeps the pseudonym
- **WHEN** a correction of an order arrives after its buyer was erased
- **THEN** the row is stored with the pseudonym of the buyer and never with the user id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestCorrectionForAnErasedBuyerKeepsThePseudonym`

### Requirement: A cash order is a sale when it is completed

`order` SHALL write into `OrderCompleted` of an order that was not paid online its lines, the goods paid, the goods undone before and whether an undo had closed the goods, all read under the order row lock. `analytics` SHALL append for it one PAID row per line, dated on the completion, and in the same batch a REFUNDED row for the part of each line that was undone before. It SHALL NOT append a row for an `OrderCompleted` with `paid_online`. Every `UndoDecided` of the order after the completion SHALL carry `cash_sale_at`, the time of the completion.

#### Scenario: Cash sales: A completed cash order counts for the seller
- **GIVEN** a seller without a sale and a cash order of 2 units of 300000
- **WHEN** the parcel is delivered and the buyer confirms the receipt
- **THEN** the revenue of the seller reads 600000 with 2 units and 1 order on the present day in Vietnam, and it read 0 before the receipt
- **VERIFIED BY**: `e2e/tests/e2e/features/analytics/net_order_facts.feature` `Cash sales: A completed cash order counts for the seller`

#### Scenario: Cash sales: The completion carries the lines and the sums
- **WHEN** a cash order of two lines with `goods_paid` 500000 is completed after a return of 200000
- **THEN** its `OrderCompleted` has both lines, `goods_paid` 500000, `goods_undone` 200000 and `goods_closed` false
- **VERIFIED BY**: `contexts/ordering/order/internal/events/completed_contract_test.go` `TestACashCompletionCarriesItsSale`

#### Scenario: Cash sales: An online order is not counted twice
- **WHEN** an order paid online is completed
- **THEN** its `OrderCompleted` carries no lines, and `analytics` keeps only the rows of `OrderPaidEvent`
- **VERIFIED BY**: `contexts/ordering/order/internal/events/completed_contract_test.go` `TestAnOnlineCompletionCarriesNoLines`, `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestAnOnlineCompletionWritesNothing`

#### Scenario: Cash sales: What was undone before is taken off at once
- **WHEN** `analytics` reads the completion of a cash order of 2 units of 250000 with `goods_undone` 200000
- **THEN** the net view shows 2 units and 300000 for it
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestEarlierUndosAreTakenOffTheCashSale`

#### Scenario: Cash sales: An order whose goods all came back is no sale
- **WHEN** a cash order is completed after a return of all goods, and in another case vouchers paid all goods and `goods_closed` is true
- **THEN** the net view has no row for either order, and nothing is divided by 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestACashOrderReturnedInFullIsNoSale`

#### Scenario: Cash sales: A return after the completion lowers the day of the sale
- **WHEN** a cash order completed on 2026-12-20 gets a return of 40 percent of its goods value on 2026-12-24
- **THEN** the revenue of 2026-12-20 falls by 40 percent of the line value, and that of 2026-12-24 does not change
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestALaterUndoCorrectsTheDayOfTheCashSale`

#### Scenario: Cash sales: Any split of undos around the completion sums to the line value
- **WHEN** all goods of a cash order are undone in any mix of steps before and after its completion
- **THEN** the rows of each line sum to 0 units and 0 dong, and no partial sum in the order of the events is below 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestAnySplitAroundTheCompletionSumsToZero`

#### Scenario: Cash sales: A return at the moment of the completion counts once
- **WHEN** the completion and the decision of a return of one cash order run at the same time
- **THEN** either the completion carries the amount and the undo has no `cash_sale_at`, or the completion does not carry it and the undo has `cash_sale_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_sale_pg_test.go` `TestACompletionAndAReturnCountTheGoodsOnce`

#### Scenario: Cash sales: A redelivered completion adds nothing
- **WHEN** the same `OrderCompleted` is consumed twice
- **THEN** `order_facts` holds each of its rows once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestARedeliveredCashSaleAddsNothing`

#### Scenario: Cash sales: A cash completion without lines is skipped and counted
- **WHEN** `analytics` reads an `OrderCompleted` with `paid_online` false and no line, or with `goods_undone` above `goods_paid`
- **THEN** the first gives no row, a warning without raw ids and one more decode failure, and the second is a decode failure
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestACashCompletionThatCannotBeReadIsCounted`

#### Scenario: Cash sales: A buyer erased before the completion stays unknown
- **WHEN** a cash order is completed after its buyer was erased in the warehouse
- **THEN** its rows carry the pseudonym and never the user id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestACashSaleOfAnErasedBuyerKeepsThePseudonym`

### Requirement: The warehouse knows when a cash order was placed

`OrderCompleted` of an order that was not paid online SHALL carry `placed_at`, the time at which the buyer placed it. `analytics` SHALL store it as `ordered_at` on the PAID rows of a cash sale and leave `ordered_at` NULL on every other row. The view `order_facts_net` SHALL give `ordered_at` for each group: the placement of a cash order, else the time of the sale. Revenue, units and orders SHALL count on the day of the sale; only what led to an order, and the consent of the buyer, SHALL be judged by `ordered_at`. The Parquet export `order_facts.parquet` SHALL contain the column.

#### Scenario: Cash sales: The time of the order is kept beside the time of the sale
- **WHEN** a cash order placed on 2026-12-15 is completed on 2026-12-20, and another order is placed and paid online on 2026-12-18
- **THEN** `order_facts_net` has `occurred_at` 2026-12-20 and `ordered_at` 2026-12-15 for the first, and 2026-12-18 in both for the second
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestTheOrderTimeOfACashSaleIsItsPlacement`

#### Scenario: Cash sales: A completion without the time of the order still counts
- **WHEN** `analytics` reads a cash completion that has lines and no `placed_at`
- **THEN** the sale is stored, and `ordered_at` of the view is the time of the sale
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/cash_facts_test.go` `TestACashCompletionWithoutAPlacementIsStored`
