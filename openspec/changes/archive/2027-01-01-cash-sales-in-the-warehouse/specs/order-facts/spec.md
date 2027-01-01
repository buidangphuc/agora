## MODIFIED Requirements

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

## ADDED Requirements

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
