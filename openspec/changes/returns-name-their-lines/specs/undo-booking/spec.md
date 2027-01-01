## ADDED Requirements

### Requirement: A full return without the shipping fee leaves the seller the fee

When all goods of an order are returned and the shipping fee is not, `payment` SHALL treat the order as not ended: the payment SHALL stay PARTIALLY_REFUNDED, and the compensations that Agora paid for goodwill refunds of the order SHALL stay with the seller. They SHALL be taken back only by an undo that leaves nothing of the value of the order.

#### Scenario: Return lines: The seller keeps the fee and the compensation

- **WHEN** 20000 of the credited worked order are given back by Agora, all its units are then returned out of a change of mind, and on an equal order they are returned as defective with the shipping
- **THEN** the first seller ends with 53393, the shipping of 32000 and the compensation of 21393, its commission sums to 0, and its payment reads PARTIALLY_REFUNDED; the second seller ends with 0 and the compensation is not kept
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/kept_compensation_test.go` `TestAFullReturnWithoutShippingKeepsTheCompensation`
