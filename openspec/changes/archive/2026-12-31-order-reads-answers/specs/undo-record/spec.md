## MODIFIED Requirements

### Requirement: Every undo is one row, written with the change that caused it

When an order is cancelled, the refund of a return is decided or a goodwill refund is made, `order` SHALL write one row in `order_undos` in the same transaction as the status, under the lock of the order row, and enqueue `UndoDecided` before every other event of the same decision. The id SHALL be `cancel:<order_id>`, `return:<return_id>` or `rpc:<refund_id>`, and `seq` SHALL count the undos of the order from 1. The parts SHALL come from `undocalc` and SHALL never change. The undo SHALL start WAITING for its booking (`undo-follow-up`). Its bearer SHALL be the one that the caller of the decision names, and the seller when none is named; a cancel can name one too. The channel SHALL be PROVIDER when the order was paid online, SELLER_CASH for a return and a goodwill refund of any other order, and NONE for a cancel of any other order.

#### Scenario: Undo record: A paid cancel writes one undo before the fact of the order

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
- **AND** the outbox holds `UndoDecided` before `ReturnChanged` for each
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAReturnByAmountTakesGoodsFirst`

#### Scenario: Undo record: A cash return is the same process

- **WHEN** a return of 82396 of the same order, bought cash on delivery, is decided
- **THEN** the undo has the channel SELLER_CASH, the same parts and the state SELLER_OWES, and `UndoDecided` carries 7106 xu and 10377 voucher
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestACashReturnIsTheSameProcess`

#### Scenario: Undo record: A failed write leaves the order unchanged

- **WHEN** building or enqueueing `UndoDecided` fails during a cancel and during a decision
- **THEN** the order and the return keep their status, and no undo and no event exist
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAFailedUndoRollsTheDecisionBack`

#### Scenario: Undo record: Eight decisions at once write one undo

- **WHEN** the seller, the sweep and a ruling decide one approved return at the same time, eight calls in all
- **THEN** one undo and one `UndoDecided` exist, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestDecisionsAtOnceWriteOneUndo`

#### Scenario: Undo record: A cancel can be borne by Agora

- **WHEN** the write of a cancel names the bearer AGORA, for an order paid online, for one bought cash on delivery, and once names none
- **THEN** the first two undos and their events have the bearer AGORA with the channels PROVIDER and NONE and the same parts as without a bearer, and the third has the bearer SELLER
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestACancelCanBeBorneByAgora`

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final. A return of a CANCELLED order SHALL NOT be approved or refunded, with the same reason, because the cancel gave everything back; it can still be rejected.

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

#### Scenario: Undo record: A cancelled order takes no more returns

- **WHEN** an order with a PENDING and an APPROVED return is CANCELLED, and the seller and staff approve the first, refund the second and reject both
- **THEN** approving and refunding fail with `RETURN_STATUS_NOT_ALLOWED`, no undo is written, and the rejections succeed
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelledOrderTakesNoMoreReturns`

#### Scenario: Undo record: A cancel and a decision at once

- **WHEN** the cancel of an order and the refund of its approved return run at the same time, 20 times
- **THEN** the undos of each order take its value once, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelAndADecisionAtOnce`
