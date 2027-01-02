# xu-refunds Specification

## Purpose
Defines how a refund of an order that was paid in the system gives the money back as money and the xu back as xu, and what its seller gives back.

## Requirements

### Requirement: A refund returns money and xu in the proportion used

The value of a payment SHALL be its `amount` plus its `xu_amount`, and every requested refund amount SHALL be a part of that value. `order` SHALL compute the split of an undo with `undocalc`: with b the value of the undos before it and v its own value, its xu are `floor(xu_amount * (b + v) / value) - floor(xu_amount * b / value)` and its money v minus these xu. `payment` SHALL add the money and the xu that the undo names under the lock of the payment row, without a split of its own, and SHALL refuse an undo whose money or xu are above what is left (`undo-booking`). The remainder SHALL be the value minus both refunded parts, and the payment SHALL read `REFUNDED` when both parts are fully refunded and `PARTIALLY_REFUNDED` before that. A payment without xu SHALL be refunded as before.

#### Scenario: XUR-1 Any split of refunds closes both parts
- **WHEN** a payment of any money and xu is refunded in any number of parts until nothing is left
- **THEN** the parts sum to its money and its xu, and no single part is negative
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestAnySplitClosesBothParts`

#### Scenario: XUR-2 Two refunds of a mixed payment return both parts
- **WHEN** a payment of 60000 dong and 40000 xu is refunded 50000 twice at the same time
- **THEN** each refund applies 30000 dong and 20000 xu, and the payment reads `REFUNDED` with 60000 dong and 40000 xu refunded
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestTwoRefundsAtOnceReturnBothParts`

#### Scenario: XUR-3 A payment of xu alone is refunded
- **WHEN** a payment of 0 dong and 100000 xu gets a refund of 30000 and a cancel
- **THEN** the first applies 30000 xu and no money, and the cancel applies the other 70000 xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestAPaymentOfXuAloneIsRefunded`

### Requirement: The seller gives back what the platform and the buyer paid

For a credited payment each refund SHALL book `REFUND_DEDUCTION` for its money and `XU_CLAWBACK` for its xu, both with the refund key as reference and none for a part of 0. The commission reversal SHALL follow the goods undone and the platform voucher clawback the sum that `UndoDecided` names (`undo-booking`). The entries SHALL be the same when the refunds come before the credit. An `XU_CLAWBACK` SHALL lower the held funds like a deduction, and `GetOrderStatement` SHALL give it a total of its own and include it in `net`.

#### Scenario: XUR-4 A full refund leaves the seller nothing
- **WHEN** orders paid with money, with both and with xu alone, each with a platform voucher, are refunded in two parts, before and after the credit
- **THEN** each seller has a net of 0, with the money as deductions, the xu as xu clawbacks and the voucher share as a voucher clawback
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestAFullRefundLeavesTheSellerNothing`

#### Scenario: XUR-5 A refunded sale is no longer held
- **WHEN** a sale of 60000 dong and 40000 xu inside the hold window is refunded in full
- **THEN** nothing of it is held
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestARefundedXuSaleIsNotHeld`

#### Scenario: XUR-6 The settlement view adds up
- **WHEN** the seller reads the statement of a sale of 60000 dong and 40000 xu after a refund of 50000
- **THEN** the total of `REFUND_DEDUCTION` is -30000, that of `XU_CLAWBACK` is -20000 and `net` is the balance that the sale gave
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementNamesTheXuTakenBack`

### Requirement: The order counts returns in order value

`order` SHALL cap the returns and goodwill refunds of an order at `total_amount + xu_amount`, also when a ruling approves a rejected return. The goods paid and every part of an undo SHALL be order value, and `UndoDecided` SHALL name the money and the xu of the undo. The sold count SHALL fall with the undo that closes the goods (`undo-record`).

#### Scenario: XUR-11 An order of 0 dong can be returned
- **WHEN** the buyer of a shipped order of 0 dong and 100000 xu asks for a return of all its units as defective, and later for one more dong without goods
- **THEN** the return is over 100000 and the second one is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_return_test.go` `TestAnOrderOfZeroCanBeReturnedForItsValue`, `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeCapsTheReturnAtTheOrderValue`

#### Scenario: XUR-12 The sold count falls at the full goods value
- **WHEN** a shipped order of 60000 dong and 40000 xu gets a decided claim without goods of 60000 and a goodwill refund of 40000
- **THEN** the sold count falls with the second, and both events carry goods of 100000 and the running sum in value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_return_pg_test.go` `TestTheSoldCountFallsAtTheFullGoodsValue`

### Requirement: The buyer reads where each part went

The notices of a refund and of a cancelled order SHALL name, for an order with xu, the xu that go back, and SHALL NOT promise money for an order of 0 dong. The order page SHALL say that the xu go to the xu account. The list on the order page of the buyer and of the seller SHALL show the money and the xu of each refund (`undo-screens`).

#### Scenario: XUR-13 The messages name money and xu
- **WHEN** refunds of orders paid with money, with both and with xu alone are announced
- **THEN** each message names only the parts that were used
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestEveryUndoEventGivesTheNoticesOfTheTable`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`

#### Scenario: XUR-14 The order page shows both parts of a refund
- **WHEN** the buyer opens an order with a refund of 30000 dong and 20000 xu and one of xu alone
- **THEN** the first shows both parts and the second its xu without an amount of money
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the money and the xu of each refund`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the money and the xu of a refund`

### Requirement: Every online ending gives both parts back

Whatever ends an order that was paid in the system, the buyer SHALL have both parts back once and the net of its seller SHALL be 0 after the full value is refunded.

#### Scenario: XUR-15 Each ending settles each kind of payment
- **WHEN** orders paid with money, with both, with xu alone and with a platform voucher end by a cancel before the settle, a cancel after it, two returns, and a goodwill refund followed by a cancel
- **THEN** in each case the undos sum to the money and the xu of the order, `payment` books exactly these parts, the net of the seller is 0, and an order cancelled without a payment gets nothing back
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestEveryOnlineEndingGivesBothPartsBack`

#### Scenario: XUR-16 Returns and a cancel give xu and money back end to end
- **WHEN** a buyer returns an order paid with money and 10000 xu in two parts, and cancels a paid order bought with xu alone
- **THEN** the first return gives its share of the xu back and the second one the rest, the payment reads `REFUNDED`, the cancel gives all its xu back, and both sellers have a balance of 0
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/xu_refunds.feature` `XUR-16 Returns and a cancel give xu and money back end to end`

### Requirement: The order returns the xu of every undo

The write of an undo with xu SHALL mark them as owed, whatever its kind and its channel. `order` SHALL call `ReturnXu` with the undo id as the refund key and the xu of the undo: at once after a cancel, a decision and a goodwill refund, and by a sweep of at most 100 undos per pass until it succeeded. The cancel for a ban and the ruling of a dispute SHALL leave it to the sweep. The mark SHALL be cleared only after an answer without an error. A failed call SHALL NOT fail the decision, and no caller SHALL wait more than 2 s for it; only the sweep MAY wait longer. The gauge `order.xu_owed` SHALL count the undos per kind whose xu have waited for more than an hour.

#### Scenario: XUR-17 Xu of a cancelled paid order come back without an announcement of payment
- **WHEN** a paid order with 37000 xu is cancelled and no event of `payment` ever arrives
- **THEN** `ReturnXu` was called once with `cancel:<order_id>` and 37000, and nothing is owed
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestTheXuOfACancelledPaidOrderComeBackWithoutPayment`

#### Scenario: XUR-18 Every kind of undo returns its own xu
- **WHEN** a paid cancel, an unpaid cancel, a return paid online, a cash return, a goodwill refund and a ruling are decided for orders with xu, and one of each for an order without xu
- **THEN** each of the first six calls names its undo id and the xu of its undo, the others make no call, and the xu of an order never pass what it used
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestEveryKindOfUndoReturnsItsXu`

#### Scenario: XUR-19 A failed return of xu is repeated
- **WHEN** `promotion` is down during the decision and for two passes of the sweep, and then answers
- **THEN** the decision succeeded, each pass stopped after the first failed call, the third pass returns the xu, and a pass after it makes no call
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestAFailedReturnOfXuIsRepeated`

#### Scenario: XUR-22 A promotion that hangs does not hold the caller
- **WHEN** `promotion` accepts `ReturnXu` and never answers while an order is cancelled, a return is decided and a goodwill refund is made
- **THEN** each call succeeds within 3 s, the xu stay owed, and the sweep returns them once `promotion` answers
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_owed_pg_test.go` `TestAHangingReturnOfXuDoesNotHoldTheCaller`

#### Scenario: XUR-20 Xu that wait are seen
- **WHEN** a cancel, a return and a goodwill refund owe xu for two hours and another cancel for ten minutes
- **THEN** the gauge reads 1 for each of the three kinds, and 0 for all of them once the xu are back
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_owed_metrics_test.go` `TestTheGaugeCountsOldOwedXuPerKind`

### Requirement: Promotion gives the xu of an undo back once

`ReturnXu` SHALL return the asked xu of an order to the lots the order took them from, at most once per order and refund key and never more than the hold of the order still has. Expired xu SHALL come back by the rule of a release. A repeat and the hold of an erased buyer SHALL answer success with 0. An order that never held xu SHALL answer `NOT_FOUND`. The call SHALL be open to a service with `promotion.reserve` only. `promotion` SHALL NOT read `payment.events`.

#### Scenario: XUR-8 A repeated call returns the xu once
- **WHEN** 20000 and 20000 xu of an order that holds 40000 xu are asked for with two keys, each twice
- **THEN** the buyer has 40000 xu back and one return entry per key
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_return_test.go` `TestAReturnGivesItsXuOnce`

#### Scenario: XUR-9 A release and a return of one order do not both pay
- **WHEN** the hold of an order is released and its xu are returned, in either order and at the same time
- **THEN** the buyer has the xu of the order back once
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_return_test.go` `TestAReleaseAndARefundPayOnce`

#### Scenario: XUR-10 An erased buyer gets no xu and stops nothing
- **WHEN** the xu of an order are asked for whose buyer was erased, and of an order that never held xu
- **THEN** the first call answers 0 and books nothing, and the second is `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestAReturnForAnErasedBuyerBooksNothing`

#### Scenario: XUR-21 Only a service with the right gives xu back
- **WHEN** a buyer, a member of staff and a service without `promotion.reserve` call `ReturnXu`
- **THEN** each gets `PERMISSION_DENIED` and no xu move
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_hold_test.go` `TestOnlyAServiceWithTheRightReturnsXu`
