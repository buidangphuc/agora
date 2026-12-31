## ADDED Requirements

### Requirement: Payment books a goodwill refund

`payment` SHALL book an `UndoDecided` of kind GOODWILL under its `undo_id`, `rpc:<refund_id>`: with channel PROVIDER as one refund of its value with source `SELLER_OR_ADMIN`, the refund id as source id and the reason `goodwill`, whose voucher share and commission follow the goods; with channel SELLER_CASH as one reversal of the platform share under its return id. When nothing is left of the payment, the refund SHALL be recorded with an applied amount of 0. An event with an id that is not a refund id, a value of 0, a value above its asked value, a channel NONE, a return id that does not fit its channel, or AGORA as the bearer SHALL be parked. A refund key that belongs to another refund SHALL be parked and SHALL NOT be retried.

#### Scenario: Goodwill booking: A goodwill refund follows the goods

- **GIVEN** the credited order of 392000 dong and 37000 xu with 397000 for goods, a voucher of 50000 and a commission of 22350, of which 82396 was returned
- **WHEN** a goodwill refund of 20000 of the goods arrives twice
- **THEN** one refund `rpc:<refund_id>` of 18275 dong and 1725 xu exists, one transfer is requested, and the seller has a voucher clawback of -2519 and a commission reversal of +1126 for it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundFollowsTheGoods`

#### Scenario: Goodwill booking: A refund of shipping returns no commission

- **WHEN** a goodwill refund of the shipping of 32000 of the untouched order is booked, and then its cancel
- **THEN** the first has no voucher clawback and no commission reversal, the second has -50000 and +22350, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundOfShippingReturnsNoCommission`

#### Scenario: Goodwill booking: A cash refund takes its share once

- **WHEN** a goodwill refund with channel SELLER_CASH, 1724 xu and a voucher part of 2518 arrives before and after the completion of its order, each twice
- **THEN** the seller has one `COD_SHARE_REVERSAL` of -4242 with the return id as reference, and no refund of a payment exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestACashGoodwillTakesItsShareOnce`

#### Scenario: Goodwill booking: A refund that comes after the cancel took everything

- **WHEN** a goodwill refund was parked, the cancel of the order refunded all that was left, and the goodwill refund is sent again
- **THEN** it is recorded with an applied amount of 0 without an entry, the record is not retried, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundAfterTheCancelIsRecordedWithZero`

#### Scenario: Goodwill booking: An impossible goodwill refund is parked

- **WHEN** a goodwill undo has a foreign id, a value of 0, a value above its asked value, the channel NONE, a cash channel without a return id, a provider channel with one, AGORA as the bearer, or the key of a refund of another payment
- **THEN** each is parked after one attempt, nothing is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAnImpossibleGoodwillRefundIsParked`
