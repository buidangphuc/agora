# undo-record Specification

## Purpose
Says how `order` decides every cancel and return as one record with fixed amounts, within what the buyer paid, and announces it once.

## Requirements

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final. A return of a CANCELLED order SHALL NOT be approved or refunded, with the same reason, because the cancel gave everything back. A cancel closes the PENDING and APPROVED claims, so they cannot be rejected either.

#### Scenario: Undo record: One call for both ways of paying

- **WHEN** the seller approves and then refunds a return of an order paid online and one of a cash-on-delivery order
- **THEN** both read `REFUND_DECIDED`, and the undo of the second is in SELLER_OWES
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
- **THEN** approving, refunding and rejecting fail with `RETURN_STATUS_NOT_ALLOWED` and no undo is written for a claim
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelledOrderTakesNoMoreReturns`

#### Scenario: Undo record: A cancel and a decision at once

- **WHEN** the cancel of an order and the refund of its approved return run at the same time, 20 times
- **THEN** the undos of each order take its value once, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelAndADecisionAtOnce`

### Requirement: Every change of a claim and of its cash is said once

`order` SHALL write one `ReturnChanged` in the transaction that gives a return a status: PENDING with its request, APPROVED, REJECTED, REFUND_DECIDED and CLOSED, with the previous status and who did it. It SHALL write one `UndoProgressed` in the transaction that moves the cash of an undo, with the previous state, the cash and the xu, and one for every other change of its stage (`undo-stages`). The event ids SHALL be `return-changed:<return_id>:<status>` and `undo-progressed:<undo_id>:<version>`, where the version counts the stages of the undo from 1 at its decision. For a decision, `UndoDecided` SHALL come before `ReturnChanged`. A cancel SHALL close each PENDING or APPROVED claim of its order with the actor of the cancel, and that `ReturnChanged` SHALL come before the `UndoDecided` of the cancel. A change that is refused or already made SHALL write none.

#### Scenario: Undo record: A return tells its way

- **WHEN** a return is requested by its buyer, approved by the sweep and decided by staff, another is rejected by the seller, and each of these calls comes twice
- **THEN** the outbox holds one `ReturnChanged` per status with the actors BUYER, SYSTEM, STAFF and SELLER, and `UndoDecided` before the one of REFUND_DECIDED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAReturnTellsEachStatusOnce`

#### Scenario: Undo record: The cash tells its way

- **WHEN** the cash of one undo is reported and confirmed, of another reported and ended by the sweep, and of a third closed by staff
- **THEN** each move wrote one `UndoProgressed` with the previous state, the cash, the xu and the next version, and a refused report wrote none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestEachMoveOfTheCashIsToldOnce`

#### Scenario: Undo record: A cancel closes the open claims

- **WHEN** an order with a pending, an approved, a rejected and a decided claim is cancelled
- **THEN** the two open claims read CLOSED with one `ReturnChanged` each before the undo, the other two keep their status and nothing changes a closed claim afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACancelClosesTheOpenClaims`; `contexts/ordering/order/internal/app/wiring_test.go` `TestAClosedClaimIsAnnouncedByTheRunningService`

### Requirement: What an order gives back never passes what was paid

`orders` SHALL hold the goods and the shipping that were paid, fixed at placement, and what is undone of each, and a CHECK SHALL keep the second at or below the first. A goodwill refund (`goodwill-refunds`) SHALL count as undone with the goods and the shipping it names. The amounts of a claim SHALL be reserved from its request until it is decided or rejected, and a decision or a goodwill refund SHALL take at most what is left without the reservations of other open claims. The goods of a claim that are no longer left SHALL be asked as shipping: a decision takes the goods of the claim up to the goods left, then the rest of the claimed amount up to the shipping left, each without the reservations. The stored split of the claim SHALL NOT change.

#### Scenario: Undo record: A goodwill refund counts as undone

- **WHEN** 100000 of the goods of a shipped order of 429000 are given back, then a return of 82396 is decided and the goodwill refund is sent again
- **THEN** 182396 goods are undone, and the undo of the return has `before_value` 100000, 7107 xu and 75289 dong
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAGoodwillRefundCountsAsUndone`

#### Scenario: Undo record: Open claims never pass what was paid

- **WHEN** random claims and goodwill refunds of one order are recorded and the claims are decided in a random order
- **THEN** each decision takes its goods up to the goods left and the rest up to the shipping left, without the other claims, and what is undone never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOpenClaimsNeverPassWhatWasPaid`

#### Scenario: Undo record: Any series closes exactly

- **WHEN** a random order gets claims, rejections, decisions, goodwill refunds and a cancel in a random order
- **THEN** no cap is passed, `before_value` of each undo is the sum of what was undone before it, and what is undone in the end is at most the value of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestAnySeriesOfUndosKeepsTheCaps`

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

### Requirement: One undo closes the goods of an order

`order` SHALL set `UndoDecided.closes_goods` for the undo that closes the goods of an order that were open before it: a cancel, a return or a goodwill refund that takes all that was paid for goods, and, when vouchers paid all goods, a cancel or a return that `all_goods_undone` marks. A goodwill refund of the shipping alone SHALL NOT set it, and a later undo of goods that are closed SHALL NOT set it again.

#### Scenario: Undo record: The goods are closed once

- **WHEN** an order with 30000 shipping whose goods a shop voucher paid wholly gets a goodwill refund of 30000 and is then cancelled because its parcel was lost, another one is returned in full, and a paid order of 392000 dong and 37000 xu gets a goodwill refund of 20000 and is then cancelled
- **THEN** the flag is false for both goodwill refunds and true for the two cancels and the return, and an undo after goods that are closed does not have it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOneUndoClosesTheGoods`, `contexts/ordering/order/internal/events/undo_test.go` `TestTheEventSaysWhichUndoClosesTheGoods`
