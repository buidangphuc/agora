# xu-settlement Specification

## Purpose
An order paid with xu alone completes, and the seller of an order with xu is paid in full.

## Requirements

### Requirement: An order of 0 dong needs no payment

`order` SHALL place every order whose `total_amount` is 0 with `PAYMENT_METHOD_NOT_NEEDED`, whatever method the buyer chose, and SHALL keep the chosen method for the other orders of the checkout. Every order that is not cash on delivery SHALL get the normal payment deadline. `CreateOrder` SHALL refuse a request that names `PAYMENT_METHOD_NOT_NEEDED` with `INVALID_ARGUMENT` and place nothing.

#### Scenario: XUS-1 A checkout with one free order keeps the method of the other
- **WHEN** a buyer checks out two shops with cash on delivery and a shop voucher covers one of the orders
- **THEN** the covered order has `PAYMENT_METHOD_NOT_NEEDED` and a payment deadline, and the other one is cash on delivery without a deadline
- **VERIFIED BY**: `contexts/ordering/order/internal/order/zero_total_test.go` `TestAnOrderOfZeroNeedsNoPaymentAndItsSiblingKeepsTheMethod`

#### Scenario: XUS-2 A client cannot ask for an order without payment
- **WHEN** a buyer sends `CreateOrder` with `PAYMENT_METHOD_NOT_NEEDED`
- **THEN** the call fails with `INVALID_ARGUMENT` and no order exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/xu_test.go` `TestCreateOrderRefusesTheMethodOfAFreeOrder`

### Requirement: Payment settles an order of 0 dong from its OrderPlaced event

For an `OrderPlaced` with `PAYMENT_METHOD_NOT_NEEDED` and a total of 0 `payment` SHALL write one PAID payment of 0 with the `xu_amount` of the order and its `PaymentSettled` row in one transaction, only when the order has no payment yet. When the undo of an unpaid cancel of the order is booked already, it SHALL write nothing and commit the record. It SHALL ignore `OrderPlaced` of every other method. An event of this method with a total other than 0 SHALL be parked. `StartPayment` and `CreatePayment` SHALL refuse such an order and store nothing.

#### Scenario: XUS-3 A redelivered placement settles once
- **WHEN** the `OrderPlaced` of an order of 0 dong with 100000 xu is delivered twice, and one of a cash-on-delivery order once
- **THEN** the first order has one PAID payment of 0 with 100000 xu and one `PaymentSettled` row, and the other has none
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestAFreeOrderIsSettledOnceByItsPlacement`

#### Scenario: XUS-4 An order cancelled before the settle ends refunded
- **WHEN** an order of 0 dong is placed and cancelled while it is pending
- **THEN** its payment reads `REFUNDED`, its seller has no entry and nothing is parked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestAFreeOrderCancelledWhilePendingCreditsNobody`

#### Scenario: XUS-5 A buyer cannot open a payment for a free order
- **WHEN** the buyer calls `StartPayment` or `CreatePayment` for an order of 0 dong, alone or with another order
- **THEN** the calls fail and no payment is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAFreeOrderOpensNoPayment`

#### Scenario: XUS-14 A placement that is read after the cancel settles nothing
- **WHEN** the undo of the cancel of a pending order of 0 dong with 100000 xu is booked, and the `OrderPlaced` of the order is delivered afterwards, and both at once 50 times
- **THEN** the first order has no payment and no `PaymentSettled` row, and of the others each has no payment or one that reads `REFUNDED`
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestAPlacementAfterTheCancelSettlesNothing`

### Requirement: The seller of an order with xu is paid in full

A payment SHALL store the `xu_amount` of its order. The credit of a seller SHALL be the amount of the payment plus its `xu_amount` plus the platform voucher share. A credit of 0 SHALL write no entry and SHALL NOT be an error. The commission SHALL stay on items minus shop discount. `GetOrderStatement` SHALL name the xu part as `xu_credited`. A provider SHALL be asked only for the money.

#### Scenario: XUS-6 The same order with and without xu gives the seller the same
- **WHEN** orders of 100000 dong are paid with money, with 60000 dong and 40000 xu, and with 100000 xu
- **THEN** each seller has the same credit, the same commission and the same net
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestTheSellerGetsTheSameWithAndWithoutXu`

#### Scenario: XUS-7 A voucher that covers the order is credited
- **WHEN** a platform voucher of 100000 covers an order, and a shop voucher covers another one
- **THEN** the first seller is credited 100000 and pays the commission, the second has no entry, and nothing is parked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestAnOrderCoveredByAVoucherIsCredited`

#### Scenario: XUS-8 The provider is asked only for the money
- **WHEN** a buyer starts a payment for an order of 60000 dong and 40000 xu
- **THEN** the attempt is over 60000 dong and the payment stores 40000 xu
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAnAttemptAsksOnlyForTheMoney`

#### Scenario: XUS-9 The seller reads the xu part of a settlement
- **WHEN** the seller of an order of 60000 dong and 40000 xu reads its statement
- **THEN** the total of `ORDER_SETTLEMENT` is 100000 and `xu_credited` is 40000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementNamesTheXuPart`

### Requirement: Order figures count the value of an order, not the money

The order facts SHALL hold the gross line values, whatever part was paid with xu. The `total_amount` of `OrderCompleted` SHALL be the money the buyer paid, so a first order bought with xu alone counts as 0 for the referral review. The seller screens SHALL show `total_amount + xu_amount` as the order value, and the order page SHALL name the part of the buyer and the part that Agora pays.

#### Scenario: XUS-10 The sales facts do not change with xu
- **WHEN** the same order is paid with money and with xu
- **THEN** both give the same order facts
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsAreTheSameWithXu`

#### Scenario: XUS-11 A first order bought with xu holds the referral reward
- **WHEN** the first order of an invited user completes with 0 dong and 100000 xu
- **THEN** the reward waits for the review
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/xu_order_test.go` `TestAFirstOrderBoughtWithXuHoldsTheReward`

#### Scenario: XUS-12 The seller sees the order value and both parts
- **WHEN** a seller opens the order list and the page of an order of 0 dong and 100000 xu
- **THEN** the list shows 100.000 and the page shows what the buyer paid and what Agora pays with xu
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx`, `apps/seller/src/features/seller/OrderDetailView.test.tsx`

#### Scenario: XUS-13 Orders paid with xu, money and both credit their sellers end to end
- **WHEN** buyers pay three orders of 30000 dong with 30000 xu, with 20000 dong and 10000 xu, and with money, and the xu order is then cancelled
- **THEN** the xu order becomes `Paid` without a payment, the three sellers have the same balance, and after the cancel the first seller has 0
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/xu_settlement.feature` `XUS-13 Orders paid with xu, money and both credit their sellers end to end`

### Requirement: The cancel of a free paid order leaves the seller nothing

The cancel of a PAID payment with an amount of 0 SHALL write one refund of 0 dong with the refund id `cancel:<order_id>`, set the payment to `REFUNDED`, take back the whole credit (its xu as `XU_CLAWBACK`, its voucher share as `PLATFORM_VOUCHER_CLAWBACK`) and reverse the whole commission, whether it comes before or after the credit. The undo SHALL be answered BOOKED with NOTHING_TO_SEND.

#### Scenario: Cancelling a free paid order takes the whole credit back

- **WHEN** a paid order of 0 dong with a platform voucher of 60000 and 40000 xu is cancelled, once before and once after
  its credit, and the cancellation is delivered twice
- **THEN** in both cases the payment reads `REFUNDED` with one refund of 0, and the seller has one credit of +100000, clawbacks
  of -40000 and -60000, the whole commission back and a net of 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestCancellingAFreePaidOrderTakesTheCreditBack`

#### Scenario: The cancel of a free order with other xu is refused

- **WHEN** the undo of the cancel names 40001 xu for a paid order of 0 dong with 40000 xu
- **THEN** it is REFUSED with SALE_MISMATCH, the payment stays PAID, and the seller keeps his credit
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestTheCancelOfAFreeOrderWithOtherXuIsRefused`
