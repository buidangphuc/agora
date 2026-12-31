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

Each `order_facts` row SHALL carry `buyer_id`, the `buyer_id` of the event the row came from (`OrderPaidEvent`, `OrderCancelled` or `ReturnRefunded`), which is the
buyer's user id. All rows of one order SHALL carry the same `buyer_id`. An event with an empty `buyer_id` SHALL be stored
with a NULL `buyer_id`; rows ingested before the column existed SHALL stay in the table with a NULL `buyer_id`. The
Parquet export `order_facts.parquet` SHALL contain the `buyer_id` column.

#### Scenario: A paid order's lines carry the buyer

- **WHEN** a buyer pays an order with two lines of different listings and the next export cycle completes
- **THEN** `order_facts.parquet` on the analytics volume has two rows for that order, each with `buyer_id` equal to
  that buyer's user id
- **VERIFIED BY**: `contexts/ordering/order/internal/events/envelope_test.go` `TestPaidEnvelopeMatchesContract`; `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsFromEnvelope`; `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestOrderFactsParquetExportHasBuyerColumn`

### Requirement: Cancel and refund events name the sale they correct

`order` SHALL write into `OrderCancelled` the lines of the order, in the form of `OrderPaidEvent`, and the paid time of the order
when it was paid. It SHALL write into `ReturnRefunded` the lines, the paid time, `goods_amount` (what the buyer paid without
shipping, or the whole total when the shipping is not below it) and `cumulative_refunded_amount` (the sum of the REFUND_DECIDED returns
of the order after this one). The values SHALL be read in the transaction of the status change, for a refund under the order row
lock, so concurrent refunds of one order carry different sums.

#### Scenario: Net order facts: A cancelled paid order names its lines and its sale time
- **WHEN** a paid order with two lines is cancelled
- **THEN** its `OrderCancelled` row carries both lines with seller, listing, variant, quantity and unit price, and `paid_at` equals the paid time and not the cancel time
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledPaidOrderNamesItsLinesAndSaleTime`

#### Scenario: Net order facts: An order cancelled without a payment has no sale time
- **WHEN** an unpaid order is cancelled
- **THEN** its `OrderCancelled` row has `previous_status` PENDING and `paid_at` is not set
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledUnpaidOrderHasNoSaleTime`

#### Scenario: Net order facts: Two returns of one order carry the running refund
- **GIVEN** a paid order of 535000 with 35000 shipping and two approved returns of 200000 and 300000
- **WHEN** both are refunded, one after the other
- **THEN** the events carry `goods_amount` 500000, `cumulative_refunded_amount` 200000 and then 500000, the lines and the paid time of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestRefundedReturnsCarryTheRunningRefund`

#### Scenario: Net order facts: Concurrent refunds never carry the same sum
- **WHEN** two approved returns of 200000 and 300000 of one order are refunded at the same time
- **THEN** one event carries its own amount and the other carries 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestConcurrentRefundsCarryDifferentSums`

### Requirement: Corrections are appended as compensating facts

`analytics` SHALL append rows to `order_facts` for `OrderCancelled`, `ReturnRefunded` and `OrderRefundRecorded` and SHALL NOT change an earlier row. Every
row SHALL carry `line_amount` and `recorded_at` (the event time). A PAID row has `line_amount` = `quantity * unit_price`. A
correction row SHALL carry the sale time as `occurred_at`, the buyer and seller of the event, and an event id
`<envelope id>-<line index>`.
- An `OrderCancelled` with `previous_status` PAID gives one row per line with status `CANCELLED`, the negative quantity and the
  negative line value. With another previous status it gives no row. When it carries a `refunded_amount`, that money was taken off
  the sale before: `line_amount` = -(line value - target(`refunded_amount`)), and the quantity is 0 when `refunded_amount` reached
  `goods_amount`.
- A `ReturnRefunded` gives one row per line with status `REFUNDED` and `line_amount` = -(target(c) - target(c - r)), where c is
  `cumulative_refunded_amount`, r is `refund_amount` and target(x) = floor(line value * min(x, `goods_amount`) / `goods_amount`).
  The quantity is reversed only by the event whose sum reaches `goods_amount`; before that it is 0.
- An `OrderRefundRecorded` gives the rows of a `ReturnRefunded` with the same amounts. With `no_sale` it gives no row.
- A `ReturnRefunded` with `goods_amount` of 0 or less is a decode failure. A correction event without lines is skipped with a
  warning and counted as a decode failure. A correction event with lines but without `paid_at` is a decode failure, because its
  rows would have no sale day.

#### Scenario: Net order facts: A cancel appends the negative of the sale
- **WHEN** `analytics` reads an `OrderCancelled` with `previous_status` PAID and two lines
- **THEN** it appends two `CANCELLED` rows with the negative quantity and line value, dated on the sale and recorded at the cancel
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCancelAppendsTheNegativeOfTheSale`

#### Scenario: Net order facts: A cancel of an unpaid order appends nothing
- **WHEN** `analytics` reads an `OrderCancelled` with `previous_status` PENDING
- **THEN** no row is written and no decode failure is counted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCancelOfAnUnpaidOrderAppendsNothing`

#### Scenario: Net order facts: Any split of refunds sums to the line value
- **WHEN** the goods value of an order is refunded in any number of returns whose events arrive in any order
- **THEN** the `REFUNDED` rows of each line sum to exactly the negative line value and the negative quantity
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestAnySplitOfRefundsSumsToTheLineValue`

#### Scenario: Net order facts: A redelivered correction adds nothing
- **WHEN** the same `OrderCancelled` and `ReturnRefunded` records are consumed twice
- **THEN** `order_facts` holds each correction row once
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestRedeliveredCorrectionAddsNothing`

#### Scenario: Net order facts: A refund without a goods value is refused
- **WHEN** a `ReturnRefunded` with `goods_amount` 0 is read
- **THEN** it fails to decode, nothing is divided and no row is written
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestRefundWithoutAGoodsValueIsADecodeFailure`

#### Scenario: Net order facts: A correction without a sale time is refused
- **WHEN** an `OrderCancelled` of a paid order or a `ReturnRefunded` has lines and no `paid_at`
- **THEN** it fails to decode and no row is written
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCorrectionWithoutASaleTimeIsADecodeFailure`

#### Scenario: Net order facts: A correction event without lines is skipped and counted
- **WHEN** an `OrderCancelled` of a paid order carries no line
- **THEN** no row is written, a warning without raw ids is logged and the decode failure counter grows by 1
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestCorrectionWithoutLinesIsSkippedAndCounted`

#### Scenario: Net order facts: A correction for an erased buyer keeps the pseudonym
- **WHEN** a correction of an order arrives after its buyer was erased
- **THEN** the row is stored with the pseudonym of the buyer and never with the user id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/order_facts_net_test.go` `TestCorrectionForAnErasedBuyerKeepsThePseudonym`

#### Scenario: Direct refund: Returns and direct refunds together sum to the line value
- **WHEN** the goods value of an order is refunded in any mix of returns and direct refunds whose events arrive in any order
- **THEN** the `REFUNDED` rows of each line sum to exactly the negative line value and the negative quantity
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_corrections_test.go` `TestAnySplitOfRefundsSumsToTheLineValue`

#### Scenario: Direct refund: A cancel after a direct refund reverses only the rest
- **WHEN** an order with any part of its goods value refunded directly is cancelled
- **THEN** the rows of the refund and of the cancel together sum to exactly the negative line value and the negative quantity
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/direct_refund_test.go` `TestACancelAfterADirectRefundReversesOnlyTheRest`, `contexts/ordering/order/internal/events/direct_refund_test.go` `TestTheCancelNamesWhatWasRefundedBefore`

#### Scenario: Direct refund: A refund without a sale corrects nothing
- **WHEN** `analytics` reads an `OrderRefundRecorded` with `no_sale`
- **THEN** no row is written and no decode failure is counted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/direct_refund_test.go` `TestARefundWithoutASaleCorrectsNothing`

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
