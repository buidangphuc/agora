## MODIFIED Requirements

### Requirement: Each undo of an online sale is a set of compensating facts

`analytics` SHALL append rows to `order_facts` for `UndoDecided` and for no other event that takes a sale back, and SHALL NOT change an earlier row. Every
row SHALL carry `line_amount` and `recorded_at` (the event time). A PAID row has `line_amount` = `quantity * unit_price`. A
correction row SHALL carry the sale time as `occurred_at`, the buyer and seller of the event, and an event id
`<envelope id>-<line index>`. Its status SHALL be `CANCELLED` for a cancel and `REFUNDED` for a return and a goodwill refund.
- An event without `sale_paid_at` (a cash order, an unpaid cancel) gives no row and is no failure.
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
- **WHEN** `analytics` reads the undo of an unpaid cancel, of a cash return and of a goodwill refund in cash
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
