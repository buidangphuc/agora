## ADDED Requirements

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

## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: The cancel of a free paid order takes the credit back

**Reason**: what it says changes, and some of its cases can no longer arise: "Only a cancel may store a refund of 0".

**Migration**: requirement "The cancel of a free paid order leaves the seller nothing" of this capability.
