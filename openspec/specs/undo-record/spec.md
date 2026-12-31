# undo-record Specification

## Purpose
Says how `order` decides every cancel and return as one record with fixed amounts, within what the buyer paid, and announces it once.

## Requirements

### Requirement: Every undo of a sale is one row, written with the change that caused it

When an order is cancelled or the refund of a return is decided, `order` SHALL write one row in `order_undos` in the same transaction as the status, under the lock of the order row, and enqueue `UndoDecided` before every older event of the same decision. The id SHALL be `cancel:<order_id>` or `return:<return_id>`, and `seq` SHALL count the undos of the order from 1. The parts SHALL come from `undocalc` and SHALL never change. The channel SHALL be PROVIDER when the order was paid online, SELLER_CASH for a return of any other order, and NONE for a cancel of any other order.

#### Scenario: Undo record: A paid cancel writes one undo before the older event

- **WHEN** a paid order of 392000 dong and 37000 xu is cancelled by its buyer
- **THEN** one undo `cancel:<order_id>` exists with seq 1, channel PROVIDER, goods 397000, shipping 32000, money 392000, xu 37000 and voucher 50000
- **AND** the outbox holds `UndoDecided` and then `OrderCancelled` for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAPaidCancelWritesOneUndoBeforeTheOlderEvent`

#### Scenario: Undo record: An unpaid cancel records what was never collected

- **WHEN** an unpaid order, a cash-on-delivery order and an order that vouchers paid in full are cancelled
- **THEN** the first two undos have the channel NONE, the full parts and the state NOT_COLLECTED, and the third has the value 0, its whole voucher and the state NOTHING_TO_SEND
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAnUnpaidCancelRecordsWhatWasNeverCollected`

#### Scenario: Undo record: A return by amount takes goods first, then shipping

- **WHEN** 82396 and then the rest of the same paid order are returned and decided
- **THEN** the undos have goods 82396 and 314604, shipping 0 and 32000, and only the second has `all_goods_undone`
- **AND** the outbox holds `UndoDecided` before `ReturnRefunded` for each
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAReturnByAmountTakesGoodsFirst`

#### Scenario: Undo record: A cash return is the same process

- **WHEN** a return of 82396 of the same order, bought cash on delivery, is decided
- **THEN** the undo has the channel SELLER_CASH, the same parts and the state SELLER_OWES, and `UndoDecided` and `CodPlatformShareReversed` carry 7106 xu and 10377 voucher
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestACashReturnIsTheSameProcess`

#### Scenario: Undo record: A failed write leaves the order unchanged

- **WHEN** building or enqueueing `UndoDecided` fails during a cancel and during a decision
- **THEN** the order and the return keep their status, and no undo and no event exist
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAFailedUndoRollsTheDecisionBack`

#### Scenario: Undo record: Eight decisions at once write one undo

- **WHEN** the seller, the sweep and a ruling decide one approved return at the same time, eight calls in all
- **THEN** one undo and one `UndoDecided` exist, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestDecisionsAtOnceWriteOneUndo`

### Requirement: An order never gives back more than was paid

`orders` SHALL hold the goods and the shipping that were paid, fixed at placement, and what is undone of each, and a CHECK SHALL keep the second at or below the first. A direct refund that `payment` announces SHALL count as undone, goods first and then shipping, and never above what is left. The amounts of a claim SHALL be reserved from its request until it is decided or rejected, and a decision SHALL take at most what is left without the reservations of other open claims. The goods of a claim that are no longer left SHALL be asked as shipping: a decision takes the goods of the claim up to the goods left, then the rest of the claimed amount up to the shipping left, each without the reservations. The cut SHALL NOT be written back to the claim; only a ruling on a rejected claim splits it again.

#### Scenario: Undo record: A direct refund counts as undone

- **WHEN** 100000 of a paid order of 429000 is refunded directly, then a return of 82396 is decided and the direct refund is delivered again
- **THEN** 182396 goods are undone, and the undo has `before_value` 100000, 7107 xu and 75289 dong
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestADirectRefundCountsAsUndone`

#### Scenario: Undo record: A direct refund above what is left does not block the queue

- **WHEN** a return of 300000 was decided and a direct refund of 200000 of the same order of 429000 arrives
- **THEN** the order counts 429000 as undone, `direct_refunded_amount` is 200000, and the event is not parked
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestADirectRefundAboveWhatIsLeftIsCut`

#### Scenario: Undo record: A claim after a direct refund gives what is left

- **WHEN** 400000 of a paid order of 500000 is refunded directly while a return of 300000 is approved, and the return is decided
- **THEN** the undo has the value 100000, and `UndoDecided` has `asked_value` 300000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAClaimGivesWhatADirectRefundLeft`

#### Scenario: Undo record: Goods a direct refund used up are given back as shipping

- **WHEN** 200000 of a paid order with goods 397000 and shipping 32000 is refunded directly while a return of 300000 of goods is approved, and the return is decided
- **THEN** the undo has the value 229000, goods 197000 and shipping 32000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAClaimTakesFromShippingWhatItsGoodsNoLongerHave`

#### Scenario: Undo record: Open claims never pass what was paid

- **WHEN** random claims and direct refunds of one order are recorded and the claims are decided in a random order
- **THEN** each decision takes its goods up to the goods left and the rest up to the shipping left, without the other claims, and what is undone never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOpenClaimsNeverPassWhatWasPaid`

#### Scenario: Undo record: Any series closes exactly

- **WHEN** a random order gets claims, rejections, decisions, direct refunds and a cancel in a random order
- **THEN** no cap is passed, `before_value` of each undo is the sum of what was undone before it, and what is undone in the end is at most the value of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestAnySeriesOfUndosKeepsTheCaps`

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final.

#### Scenario: Undo record: One call for both ways of paying

- **WHEN** the seller approves and then refunds a return of an order paid online and one of a cash-on-delivery order
- **THEN** both read `REFUND_DECIDED`, the second with `money_state` SELLER_OWES
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestDecideReturnIsOneCallForBothWaysOfPaying`

#### Scenario: Undo record: A decision out of order is refused

- **WHEN** the seller refunds a PENDING or a REJECTED return, approves a decided one, or sends no decision
- **THEN** the first three fail with `RETURN_STATUS_NOT_ALLOWED`, the last with `INVALID_ARGUMENT`, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestADecisionOutOfOrderIsRefused`

#### Scenario: Undo record: Only the seller and staff decide

- **WHEN** a visitor, the buyer, another seller, a member of staff without `return.decide` and a service call `DecideReturn`
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and the return keeps its status
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`
