# xu-refunds Specification

## Purpose
Defines how a refund of an order that was paid in the system gives the money back as money and the xu back as xu, and what its seller gives back.

## Requirements

### Requirement: A refund returns money and xu in the proportion used

The value of a payment SHALL be its `amount` plus its `xu_amount`, and every requested refund amount SHALL be a part of that value. After refunds with a total value T the refunded xu SHALL be `floor(xu_amount * T / value)` and the refunded money T minus these xu; one refund SHALL apply the difference to the refunds before it. `payment` SHALL compute the split under the lock of the payment row. The remainder SHALL be the value minus both refunded parts, and the payment SHALL read `REFUNDED` when both parts are fully refunded and `PARTIALLY_REFUNDED` before that. A payment without xu SHALL be refunded as before.

#### Scenario: XUR-1 Any split of refunds closes both parts
- **WHEN** a payment of any money and xu is refunded in any number of parts until nothing is left
- **THEN** the parts sum to its money and its xu, and no single part is negative
- **VERIFIED BY**: `packages/go/pkg/refundsplit/refundsplit_test.go` `TestAnySplitClosesBothParts`

#### Scenario: XUR-2 Two refunds of a mixed payment return both parts
- **WHEN** a payment of 60000 dong and 40000 xu is refunded 50000 twice at the same time
- **THEN** each refund applies 30000 dong and 20000 xu, and the payment reads `REFUNDED` with 60000 dong and 40000 xu refunded
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestTwoRefundsAtOnceReturnBothParts`

#### Scenario: XUR-3 A payment of xu alone is refunded
- **WHEN** a payment of 0 dong and 100000 xu gets a refund of 30000, one of 80000 and a cancel
- **THEN** the first applies 30000 xu and no money, the second is refused, and the cancel applies the other 70000 xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestAPaymentOfXuAloneIsRefunded`

### Requirement: The seller gives back what the platform and the buyer paid

For a credited payment each refund SHALL book `REFUND_DEDUCTION` for its money and `XU_CLAWBACK` for its xu, both with the refund key as reference and none for a part of 0. The commission reversal and the platform voucher clawback SHALL follow the refunded value over the value of the payment. The entries SHALL be the same when the refunds come before the credit. An `XU_CLAWBACK` SHALL lower the held funds like a deduction, and `GetOrderSettlement` SHALL name it as `xu_clawback` and include it in `net`.

#### Scenario: XUR-4 A full refund leaves the seller nothing
- **WHEN** orders paid with money, with both and with xu alone, each with a platform voucher, are refunded in two parts, before and after the credit
- **THEN** each seller has a net of 0, with the money as deductions, the xu as xu clawbacks and the voucher share as a voucher clawback
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestAFullRefundLeavesTheSellerNothing`

#### Scenario: XUR-5 A refunded sale is no longer held
- **WHEN** a sale of 60000 dong and 40000 xu inside the hold window is refunded in full
- **THEN** nothing of it is held
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestARefundedXuSaleIsNotHeld`

#### Scenario: XUR-6 The settlement view adds up
- **WHEN** the seller reads the settlement of a sale of 60000 dong and 40000 xu after a refund of 50000
- **THEN** `refund_deducted` is 30000, `xu_clawback` is 20000 and `net` is the balance that the sale gave
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestTheSettlementNamesTheXuTakenBack`

### Requirement: A refund is announced with both parts

`PaymentRefunded` SHALL carry the refunded xu as `xu_amount` and SHALL be written for every refund whose money or xu is above 0. `requested_amount` SHALL be the asked value, `amount` and `refunded_total` SHALL stay money. A provider SHALL be asked for the money of a refund only, and not at all when it is 0. `PaymentTransaction` and `PaymentRefund` SHALL carry the xu parts.

#### Scenario: XUR-7 A refund of xu alone is announced and sends no money
- **WHEN** a payment of 0 dong and 100000 xu, and one of 60000 dong and 40000 xu paid through a provider, are refunded in full
- **THEN** the first event has an amount of 0 and 100000 xu and goes out without a provider refund, and the provider refund of the second is 60000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestARefundOfXuAloneIsAnnouncedWithoutMoney`

### Requirement: Promotion returns the xu of a refund once

`promotion` SHALL consume `PaymentRefunded` with the group `promotion.payment` and return its `xu_amount` to the lots the order took them from, at most once per refund key and never more than the hold of the order still has. Expired xu SHALL come back by the rule of a release. A refund without xu SHALL be ignored. A hold without a user SHALL be acknowledged without a booking. A refund with xu that names no order or no refund key, or whose order has no hold, SHALL be parked on `payment.events.promotion.dlq`.

#### Scenario: XUR-8 A redelivered refund returns the xu once
- **WHEN** refunds of 20000 and 20000 xu of an order that holds 40000 xu are delivered, each twice
- **THEN** the buyer has 40000 xu back and one return entry per refund
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_refund_test.go` `TestARefundReturnsItsXuOnce`

#### Scenario: XUR-9 A release and a refund of one order do not both pay
- **WHEN** an order is released and its late payment refunded, in either order and at the same time
- **THEN** the buyer has the xu of the order back once
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_return_test.go` `TestAReleaseAndARefundPayOnce`

#### Scenario: XUR-10 An erased buyer gets no xu and stops nothing
- **WHEN** the refund of an order arrives whose buyer was erased, and one of an order that never held xu
- **THEN** the first is acknowledged and books nothing, and the second is parked
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/xu_refund_test.go` `TestARefundOfAnErasedBuyerBooksNothing`, `contexts/growth/promotion/internal/consumer/xu_refund_test.go` `TestAnUnusableXuRefundIsParked`

### Requirement: The order counts returns in order value

`order` SHALL cap the returns and direct refunds of an order at `total_amount + xu_amount`, also when a ruling approves a rejected return. The goods amount of `ReturnRefunded`, `OrderRefundRecorded` and `OrderCancelled` SHALL include the xu, and a direct refund SHALL be recorded with its money plus its xu. The sold count SHALL fall when the refunded value reaches that goods amount. The three events SHALL name the xu of the order or of the refund.

#### Scenario: XUR-11 An order of 0 dong can be returned
- **WHEN** the buyer of a shipped order of 0 dong and 100000 xu asks for a return without an amount, and later for one more dong
- **THEN** the return is over 100000 and the second one is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_return_test.go` `TestAnOrderOfZeroCanBeReturnedForItsValue`, `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeCapsTheReturnAtTheOrderValue`

#### Scenario: XUR-12 The sold count falls at the full goods value
- **WHEN** a paid order of 60000 dong and 40000 xu gets a refunded return of 60000 and a direct refund of 24000 dong and 16000 xu
- **THEN** the sold count falls with the second, and both events carry goods of 100000 and the running sum in value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_return_pg_test.go` `TestTheSoldCountFallsAtTheFullGoodsValue`, `contexts/ordering/order/internal/events/direct_refund_test.go` `TestADirectRefundWithXuCountsInValue`

### Requirement: The buyer reads where each part went

The notifications of a refund and of a cancelled paid order SHALL say, for an order with xu, that the xu go to the xu account, and SHALL NOT promise money for an order of 0 dong. The refunds on the order page of the buyer and of the seller SHALL show the money and the xu of each refund.

#### Scenario: XUR-13 The messages name money and xu
- **WHEN** refunds of orders paid with money, with both and with xu alone are announced
- **THEN** each message names only the parts that were used
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/xu_refund_text_test.go` `TestTheRefundMessagesNameMoneyAndXu`

#### Scenario: XUR-14 The order page shows both parts of a refund
- **WHEN** the buyer opens an order with a refund of 30000 dong and 20000 xu and one of xu alone
- **THEN** the first shows both parts and the second its xu without an amount of money
- **VERIFIED BY**: `apps/buyer/src/features/payment/OrderRefunds.test.tsx` `shows the money and the xu of each refund`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the money and the xu of a refund`

### Requirement: Every online ending gives both parts back

Whatever ends an order that was paid in the system, the buyer SHALL have both parts back once and the net of its seller SHALL be 0 after the full value is refunded.

#### Scenario: XUR-15 Each ending settles each kind of payment
- **WHEN** orders paid with money, with both, with xu alone and with a platform voucher end by a cancel before the settle, a cancel after it, two returns, and a direct refund followed by a cancel
- **THEN** in each case the refunds sum to the money and the xu of the order, the net of the seller is 0, and an order cancelled without a payment gets nothing back
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/xu_refund_test.go` `TestEveryOnlineEndingGivesBothPartsBack`

#### Scenario: XUR-16 Returns and a cancel give xu and money back end to end
- **WHEN** a buyer returns an order paid with money and 10000 xu in two parts, and cancels a paid order bought with xu alone
- **THEN** the first return gives its share of the xu back and the second one the rest, the payment reads `REFUNDED`, the cancel gives all its xu back, and both sellers have a balance of 0
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/xu_refunds.feature` `XUR-16 Returns and a cancel give xu and money back end to end`
