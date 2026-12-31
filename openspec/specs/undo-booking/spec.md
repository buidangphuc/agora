# undo-booking Specification

## Purpose
Says how `payment` books an undo that `order` decided: once per key, with its own parts, and with voucher and commission that follow the goods.

## Requirements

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

### Requirement: Payment books every undo once

`payment` SHALL read `UndoDecided` from `order.events` as the only event that takes a sale back, and book it under its `undo_id`: a CANCEL with channel PROVIDER refunds what is left of the payment, a RETURN or a GOODWILL with channel PROVIDER refunds its value, a RETURN or a GOODWILL with channel SELLER_CASH takes its xu and voucher part from the platform share, and a CANCEL with channel NONE voids the open payment. An event with an id that is booked already SHALL change nothing.

#### Scenario: Undo booking: An undo is booked once

- **WHEN** the `UndoDecided` of a return arrives twice and eight times at once, and `OrderCancelled` of another order arrives without an undo
- **THEN** the payment has one refund with the key `return:<return_id>` and one transfer is requested, and nothing is booked for the other order
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoIsBookedOnce`

#### Scenario: Undo booking: A cancel gives back all that is left

- **WHEN** 82396 of an order with a value of 429000 was returned, and the `UndoDecided` of its cancel arrives twice
- **THEN** one refund `cancel:<order_id>` of 346604 exists and the payment reads REFUNDED
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelUndoGivesBackAllThatIsLeft`

#### Scenario: Undo booking: An unpaid cancel moves no money

- **WHEN** `UndoDecided` with kind CANCEL and channel NONE arrives for an order with an open payment, for one without a payment, and for one whose payment was settled meanwhile
- **THEN** the first payment is void, nothing is written for the second, and the third is refunded in full once
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUnpaidCancelUndoMovesNoMoney`

#### Scenario: Undo booking: A cash return takes its share once

- **WHEN** `UndoDecided` with channel SELLER_CASH, 7106 xu and a voucher part of 10377 arrives before and after the completion of its order, each twice
- **THEN** the seller has one `COD_SHARE_REVERSAL` of -17483 and no refund of a payment exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACashUndoTakesItsShareOnce`

#### Scenario: Undo booking: An impossible event is parked

- **WHEN** an `UndoDecided` has no id, no order, no seller, a negative part, parts that do not add up to its value, a return through the provider above its asked value, or a kind and channel that do not fit
- **THEN** it is parked on `order.events.payment-settlement.dlq`, nothing is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnImpossibleUndoIsParked`

### Requirement: Voucher and commission go back with the goods

For a refund booked from `UndoDecided`, `payment` SHALL store the goods value of the order, the goods and the voucher undone so far and whether all goods are undone with the refund. The commission that has gone back after it SHALL be `floor(commission x goods undone / goods paid)`, and the platform voucher share the sum named by the event. Each entry SHALL be the difference to what earlier refunds of the payment took back, and never negative. A refund that completes the value of the payment SHALL take back the rest of both, unless vouchers paid all goods of the order and neither its undo nor an earlier one of the payment, also one of value 0, says that all goods are undone: then the buyer keeps the goods, and only the undo that closes them SHALL take back both. Every refund SHALL carry these sums, except one of money that settled after an unpaid cancel, which has no credit. A refund of value 0 is the exception: unless it is the cancel of an order with a value of 0, it SHALL book no entry, and the next refund of a value closes the difference.

#### Scenario: Undo booking: A partial return follows the goods

- **GIVEN** a credited order of 392000 dong and 37000 xu with 397000 for goods, a platform voucher of 50000 and a commission of 22350
- **WHEN** a return with a goods value of 82396 is booked from `UndoDecided`
- **THEN** the seller has a deduction of -75290, an xu clawback of -7106, a voucher clawback of -10377 and a commission reversal of +4638
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAPartialUndoFollowsTheGoods`

#### Scenario: Undo booking: The credit after the undo gives the same entries

- **WHEN** the same return and the return of the rest are booked before the seller is credited, and the credit follows
- **THEN** the entries are the same as with the credit first, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestTheCreditAfterAnUndoGivesTheSameEntries`

#### Scenario: Undo booking: A goodwill refund before a return leaves no rest

- **WHEN** a goodwill refund of 100000 of the goods, a return of 82396 and the cancel of the rest of the same order are booked
- **THEN** the voucher clawbacks are 12594, 10377 and 27029, the commission reversals 5629, 4639 and 12082, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundBeforeAReturnLeavesNoRest`

#### Scenario: Undo booking: An undo booked after a later undo

- **GIVEN** the worked order and a parked return of 50000
- **WHEN** a later return of 132000 is booked and then the parked one, with the credit before or after
- **THEN** the voucher share and commission taken back stay 18891 and 8444
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestAnUndoBookedAfterALaterUndoTakesNothingForTheLaterOne`

#### Scenario: Undo booking: A parked undo completes a payment of goods that vouchers paid

- **GIVEN** an order whose vouchers paid all goods, and a parked undo of its shipping
- **WHEN** the undo that says all goods are undone is booked first and the parked one then completes the value of the payment
- **THEN** the whole commission and the whole voucher share are back
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_targets_test.go` `TestRefundTargetsFollowTheGoods`, `contexts/payment/payment/internal/store/undo_agreement_test.go` `TestAnySeriesBooksTheSameInBothStoresAndReconciles`

#### Scenario: Undo booking: An order that vouchers paid closes with its cancel

- **WHEN** an order of 100000 with shipping 30000 and a platform voucher of 130000 is credited and its cancel arrives as `UndoDecided` with value 0
- **THEN** the voucher clawback is -130000, the commission reversal +5000 and the balance of the seller 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelOfAFreeOrderClosesTheVoucher`

#### Scenario: Goodwill booking: Goods that vouchers paid stay sold

- **GIVEN** two credited orders with goods of 100000, shipping of 30000, a platform voucher of 100000 and a commission of 5000
- **WHEN** a goodwill refund of the 30000 of the first is booked, and of the second one of 29999 and then its cancel, each with the credit before and after it
- **THEN** the first has a deduction of -30000, no voucher clawback and no commission reversal, and its seller keeps 95000; the cancel of the second has -100000 and +5000, and its seller ends at 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundLeavesTheVoucherOfKeptGoods`

#### Scenario: Undo booking: An undo of value 0 books nothing

- **WHEN** a goodwill refund of all goods of the worked order is booked, then a return with a value of 0 that names all goods undone, and then the undo of the shipping
- **THEN** the return books no entry, and after the last undo the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoOfValueZeroBooksNothing`

#### Scenario: Undo booking: Any series of refunds ends at zero

- **WHEN** a random order gets returns, goodwill refunds and a cancel in a random order, with the credit at a random place and every event twice
- **THEN** no entry has the wrong sign, and after the last refund the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_property_test.go` `TestAnySeriesOfUndosEndsAtZero`

#### Scenario: Undo booking: Both stores and reconciliation agree

- **WHEN** random series of goodwill refunds, returns and a cancel are booked in the in-memory store and in Postgres, with the credit at a random place
- **THEN** after every step both have the same entries, what was taken back follows the rules above, and reconciliation reports nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_agreement_test.go` `TestAnySeriesBooksTheSameInBothStoresAndReconciles`

#### Scenario: Undo booking: Sums that cannot be are refused

- **WHEN** an undo names more goods undone than paid, a negative voucher sum, or a value that is not its goods plus its shipping
- **THEN** it is parked after one attempt, no entry is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnImpossibleUndoIsParked`
