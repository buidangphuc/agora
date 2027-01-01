## MODIFIED Requirements

### Requirement: Order decides a goodwill refund like every other undo

`order` SHALL decide a goodwill refund under the lock of the order row and write one undo `rpc:<refund_id>` of kind GOODWILL with `UndoDecided` in the same transaction. The caller names the goods and the shipping to give back; the parts SHALL come from `undocalc`. The goods and the shipping SHALL each be at most what is left of them without what the claims that are PENDING or APPROVED reserve (`undo-record`) and what the open holds reserve (`dispute-holds`). Of an order without a paid time the goods SHALL also be at most what is left without the largest REJECTED claim that the buyer can still dispute, counted with the goods that a ruling would give for it now, so that claims for the same goods are not reserved twice; a claim that is only rejected SHALL NOT hold the shipping. Else the call SHALL fail with `FAILED_PRECONDITION`, reason `REFUND_ABOVE_REST` and both rests. The buyer SHALL have paid: the order has a paid time and is PAID, SHIPPED or COMPLETED, or it has none, is delivered and is SHIPPED or COMPLETED, else the reason is `ORDER_NOT_REFUNDABLE`. A refund of a PAID order that would leave all its goods undone, or nothing of an order whose vouchers paid all goods, SHALL fail with the reason `CANCEL_ORDER_INSTEAD`. A goodwill refund SHALL close the goods only when goods were paid and the goods undone reach them; then the sold count SHALL fall as after a return. When vouchers paid all goods, a goodwill refund SHALL NOT close the goods or take the voucher part of the goods back, because the buyer keeps the goods;
once every unit is back it SHALL keep `all_goods_undone`. A goodwill refund SHALL have no time limit and SHALL give no voucher back.

#### Scenario: Goodwill: A part of an order is given back

- **GIVEN** a shipped order of 392000 dong and 37000 xu with 397000 for goods, of which a return of 82396 is decided
- **WHEN** its seller gives 20000 of the goods back with the refund id R1
- **THEN** the undo `rpc:R1` has seq 2, channel PROVIDER, 18275 dong, 1725 xu and a voucher part of 2519, and one `UndoDecided` with the kind GOODWILL and the bearer SELLER exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundWritesOneUndo`

#### Scenario: Goodwill: The value of an open return cannot be taken

- **WHEN** a claim of 300000 without goods on the untouched order waits for its answer, and staff refund 97001 of the goods, then 97000 with the shipping of 32000
- **THEN** the first fails with `REFUND_ABOVE_REST`, `goods_left` 97000 and `shipping_left` 32000, the second succeeds, and the claim can still be decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundCannotTakeTheValueOfAnOpenReturn`

#### Scenario: Goodwill: Claims of the same goods are reserved once

- **WHEN** a completed cash order of 500000 has a claim of 300000 without goods rejected and a second one of 300000 rejected or still open, both inside the time for a dispute, and the seller refunds 200001 and then 200000 of the goods
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 200000 and the second succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAClaimAskedAgainAfterARejectionIsReservedOnce`

#### Scenario: Goodwill: A full refund before shipping is refused

- **WHEN** a paid order that is not shipped gets a refund of all its goods, of 300000 and then of the last 97000, and of the whole shipping fee alone
- **THEN** the first and the third fail with `CANCEL_ORDER_INSTEAD` and write nothing, the others succeed, and after shipping the last 97000 are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAFullRefundBeforeShippingIsRefused`

#### Scenario: Goodwill: The buyer keeps goods that vouchers paid

- **GIVEN** an order with goods of 100000 and shipping of 30000, of which a platform voucher paid 100000
- **WHEN** staff give back the shipping of 30000 once the order is shipped, and on two equal orders 10000 before a return of every unit as defective, and 29999 before a cancel of the paid order
- **THEN** the first undo has a voucher part of 0, `all_goods_undone` is false and the sold count stays; the return of 20000 and the cancel of 1 each carry the voucher of 100000 and `all_goods_undone`; and a refund of 30000 before shipping fails with `CANCEL_ORDER_INSTEAD`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundLeavesGoodsThatVouchersPaid`

#### Scenario: Goodwill: An order that nobody paid cannot be refunded

- **WHEN** a refund is asked for an unpaid online order, a cash order that is placed or on the road, and a cancelled order that was paid
- **THEN** each fails with `ORDER_NOT_REFUNDABLE` and writes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundNeedsAPaidOrder`

#### Scenario: Goodwill: Refunds and returns at once keep the caps

- **WHEN** eight goodwill refunds, two decisions of returns and a new request reach one order at the same time
- **THEN** no call fails with an internal error, and what is undone and reserved never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestGoodwillAndReturnsAtOnceKeepTheCaps`

#### Scenario: Goodwill: Goods given back leave the sold count once

- **WHEN** the goods of a completed order are given back in part by a return and the rest by a goodwill refund, and then its shipping
- **THEN** the sold count of its listings falls once, with the refund that takes the last goods
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestGoodsGivenBackLeaveTheSoldCountOnce`

#### Scenario: Goodwill: A failed write leaves the order unchanged

- **WHEN** building or enqueueing `UndoDecided` fails during a goodwill refund of an online and of a cash order
- **THEN** no undo, no claim and no event exist, and nothing of the order is undone
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAFailedGoodwillRefundLeavesTheOrderUnchanged`

#### Scenario: Goodwill: A cash order is refundable once delivered

- **WHEN** a shipped and a completed cash order, each with and without a delivery, get a refund
- **THEN** only the delivered ones are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACashGoodwillNeedsADelivery`

#### Scenario: Return lines: A rejected return does not hold the fee

- **WHEN** a return of all units of the worked order of 397000 goods and 32000 shipping, bought in cash, is rejected, and staff give the 32000 as goodwill: after the same units were claimed again out of a change of mind and decided, on an equal order after 397000 without goods were decided, and on a third with no other claim, whose return staff then rule for the buyer
- **THEN** all three goodwill refunds are accepted, and the ruling on the third gives 397000 goods and no shipping, 429000 in all
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARejectedReturnDoesNotHoldTheFee`

#### Scenario: Goodwill: The value of a rejected cash return can be given later

- **GIVEN** a completed cash order of 500000 whose claim of 300000 without goods was rejected
- **WHEN** the seller refunds 300000 of the goods on day 6, again on day 8 after the return window, and for an equal order on the day after the buyer lost his dispute
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 200000, and the other two succeed
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheValueOfARejectedCashReturnCanBeGivenLater`

#### Scenario: Goodwill: A disputed return keeps its value

- **GIVEN** an online and a cash order of 500000, each with a rejected claim of 300000 without goods and an open hold
- **WHEN** the seller refunds 200001 and then 200000 of the goods, and staff then rule for the buyer
- **THEN** the first fails with `REFUND_ABOVE_REST`, the second succeeds, and the ruling gives 300000 on both orders
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestADisputedReturnKeepsItsValue`

#### Scenario: Goodwill: Only a dispute holds the fee

- **GIVEN** two completed cash orders with 397000 for goods and 32000 for shipping, whose returns of all goods as defective, 429000 with the shipping, were rejected
- **WHEN** the seller gives the 32000 as goodwill, on the first before the buyer disputes and on the second after it, and staff award everything on both
- **THEN** the first refund is accepted and its ruling gives 397000, the second fails with `REFUND_ABOVE_REST` and `shipping_left` 0 and its ruling gives 429000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestOnlyADisputeHoldsTheFee`
