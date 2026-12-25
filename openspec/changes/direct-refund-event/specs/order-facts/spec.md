## MODIFIED Requirements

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
