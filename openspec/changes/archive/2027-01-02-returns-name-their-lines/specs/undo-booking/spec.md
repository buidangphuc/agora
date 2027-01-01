## ADDED Requirements

### Requirement: A full return without the shipping fee leaves the seller the fee

When goods were paid, all of them are undone by returns or claims without goods and the shipping fee is not undone by any undo, `payment` SHALL treat the order as not ended: the payment SHALL stay PARTIALLY_REFUNDED, and the compensations that Agora paid for goodwill refunds of the order SHALL stay with the seller. They SHALL be taken back by an undo that the seller bears and that leaves nothing of the value of the order, also when a goodwill refund that Agora bore gave the shipping before. When vouchers paid all goods and the shipping was paid, a return of all goods without the fee has the value 0 and the payment SHALL stay PAID. When vouchers paid everything, the payment SHALL read REFUNDED after it, because nothing of 0 is left.

#### Scenario: Return lines: The seller keeps the fee and the compensation

- **WHEN** 20000 of the credited worked order are given back by Agora, all its units are then returned out of a change of mind, and on an equal order they are returned as defective with the shipping
- **THEN** the first seller ends with 53393, the shipping of 32000 and the compensation of 21393, its commission sums to 0, and its payment reads PARTIALLY_REFUNDED; the second seller ends with 0 and the compensation is not kept
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/kept_compensation_test.go` `TestAFullReturnWithoutShippingKeepsTheCompensation`

#### Scenario: Return lines: Agora gave the fee before or after the return

- **WHEN** Agora gives back the 32000 shipping of the credited worked order and all units are then returned out of a change of mind, and on an equal order the two undos come in the other order
- **THEN** the first seller ends with 0, because the return leaves nothing of 429000 and takes the compensation of 32000 back, the second keeps 32000, and both payments read REFUNDED
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/kept_compensation_test.go` `TestAgoraGaveTheFeeBeforeOrAfterTheReturn`

#### Scenario: Return lines: The payment of an order that vouchers paid

- **WHEN** all units of an order come back out of a change of mind, once with its goods of 100000 paid by a voucher and 30000 shipping paid, and once with a voucher of 130000 that paid everything
- **THEN** the first payment stays PAID and the second reads REFUNDED, both undos have the value 0, and the sellers give back the voucher of the goods and keep the shipping
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/kept_compensation_test.go` `TestThePaymentOfAnOrderThatVouchersPaid`

#### Scenario: Return lines: The last goodwill on goods that vouchers paid takes the compensation back

- **WHEN** vouchers paid the goods of 100000 of an order with 30000 shipping, Agora gives 10000 back as goodwill, all units come back out of a change of mind, and the seller gives 20000 back as goodwill
- **THEN** the seller ends with 0, the compensation of 10000 is not kept, and the payment reads REFUNDED
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/kept_compensation_test.go` `TestTheLastGoodwillOnGoodsThatVouchersPaidTakesTheCompensationBack`
