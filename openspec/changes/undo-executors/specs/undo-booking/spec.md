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

## MODIFIED Requirements

### Requirement: Voucher and commission of an undo follow the goods

For a refund booked from `UndoDecided`, `payment` SHALL store the goods value of the order, the goods and the voucher undone so far, the value undone according to `order` (`before_value + value`) and whether all goods are undone with the refund. The commission that has gone back after it SHALL be `floor(commission x goods / goods paid)`, and the platform voucher share the sum named by the event, where `goods` is the goods undone named by the event plus the refunded value of the payment that the value undone does not contain, counted at most up to the sum of the refunds that `payment` decided itself (`SELLER_OR_ADMIN` without an undo, so no goodwill refund of `order`), and `goods` is at most the goods paid. When there is such a part, the voucher share SHALL be at least `floor(share x goods / goods paid)` and at most the whole share. For an order without goods paid, the commission goes back when all goods are undone and the voucher share is the sum named by the event. Each entry SHALL be the difference to what earlier refunds of the payment took back, and never negative. A refund that completes the value of the payment SHALL take back the rest of both, unless vouchers paid all goods of the order, its undo does not say that all goods are undone and no direct refund that `order` had not counted is part of the refunded value: then the buyer keeps the goods, and only the undo that closes them SHALL take back both. A refund of value 0 is the exception: unless it is the cancel of an order with a value of 0, it SHALL book no entry, and the next refund of a value closes the difference.

#### Scenario: Undo booking: A partial return follows the goods

- **GIVEN** a credited order of 392000 dong and 37000 xu with 397000 for goods, a platform voucher of 50000 and a commission of 22350
- **WHEN** a return with a goods value of 82396 is booked from `UndoDecided`
- **THEN** the seller has a deduction of -75290, an xu clawback of -7106, a voucher clawback of -10377 and a commission reversal of +4638
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAPartialUndoFollowsTheGoods`

#### Scenario: Undo booking: The credit after the undo gives the same entries

- **WHEN** the same return and the return of the rest are booked before the seller is credited, and the credit follows
- **THEN** the entries are the same as with the credit first, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestTheCreditAfterAnUndoGivesTheSameEntries`

#### Scenario: Undo booking: A direct refund before the undo does not leave a rest

- **WHEN** 100000 of the same order was refunded directly, then the return of 82396 and the cancel of the rest are booked
- **THEN** the return takes back a voucher share of 11316 and returns a commission of 5059, and after the cancel the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoCorrectsAnEarlierDirectRefund`

#### Scenario: Undo booking: A direct refund that the order had not seen

- **WHEN** 300000 was refunded directly and an undo of 200000, decided without knowing it, arrives
- **THEN** 129000 is refunded, the payment reads REFUNDED, the whole voucher share and commission are back, and the record is not parked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoNeverPassesWhatThePaymentHasLeft`

#### Scenario: Undo booking: An unseen direct refund that leaves a rest

- **GIVEN** the worked order with a value of 429000, and a direct refund that `order` has not counted
- **WHEN** 200000 was refunded directly and a return of 197000 is booked, or 100000 and a return of 82396, with the credit before or after
- **THEN** the voucher share and commission taken back are the ones of an `order` that had seen the refund: 50000 and 22350 with a balance of 32000 in the first case, 11316 and 5059 for the return in the second
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoCountsADirectRefundThatTheOrderHadNotSeen`, `TestAnUnseenDirectRefundBooksWhatASeenOneBooks`

#### Scenario: Undo booking: An undo booked after a later undo

- **GIVEN** the worked order, a parked return of 50000 and no direct refund
- **WHEN** a later return of 132000 is booked and then the parked one, with the credit before or after
- **THEN** the voucher share and commission taken back stay 18891 and 8444
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestAnUndoBookedAfterALaterUndoTakesNothingForTheLaterOne`

#### Scenario: Undo booking: The voucher of unseen shipping follows at the next refund

- **GIVEN** an order with a value of 10000, no goods paid and a platform voucher of 100000, and a direct refund of 1000 that `order` has not counted
- **WHEN** a return of 5000 that names a voucher of 10000 is booked and then the cancel of the rest
- **THEN** 10000 of the voucher is back after the return and 100000 after the cancel
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestAnUnseenDirectRefundOfShippingLeavesItsVoucherToTheNextRefund`

#### Scenario: Undo booking: An order that vouchers paid closes with its cancel

- **WHEN** an order of 100000 with shipping 30000 and a platform voucher of 130000 is credited and its cancel arrives as `UndoDecided` with value 0
- **THEN** the voucher clawback is -130000, the commission reversal +5000 and the balance of the seller 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelOfAFreeOrderClosesTheVoucher`

#### Scenario: Undo booking: An undo of value 0 books nothing

- **WHEN** 397000 of the worked order was refunded directly and a return with a value of 0 that names all goods undone is booked, followed by the cancel of the rest
- **THEN** the return books no entry, and after the cancel the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoOfValueZeroBooksNothing`

#### Scenario: Undo booking: Any series of refunds ends at zero

- **WHEN** a random order gets returns, direct refunds and a cancel in a random order, with the credit at a random place and every event twice
- **THEN** no entry has the wrong sign, and after the last refund the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_property_test.go` `TestAnySeriesOfUndosAndDirectRefundsEndsAtZero`

#### Scenario: Undo booking: Both stores and reconciliation agree

- **WHEN** random series of direct refunds, returns and a cancel are booked in the in-memory store and in Postgres, with the credit at a random place
- **THEN** after every step both have the same entries, what was taken back follows the rules above, and reconciliation reports nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_agreement_test.go` `TestAnySeriesBooksTheSameInBothStoresAndReconciles`

#### Scenario: Goodwill booking: Goods that vouchers paid stay sold

- **GIVEN** two credited orders with goods of 100000, shipping of 30000, a platform voucher of 100000 and a commission of 5000
- **WHEN** a goodwill refund of the 30000 of the first is booked, and of the second one of 29999 and then its cancel, each with the credit before and after it
- **THEN** the first has a deduction of -30000, no voucher clawback and no commission reversal, and its seller keeps 95000; the cancel of the second has -100000 and +5000, and its seller ends at 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundLeavesTheVoucherOfKeptGoods`

#### Scenario: Goodwill booking: An unseen direct refund completes goods that vouchers paid

- **GIVEN** a credited order with goods of 100000 paid by a voucher, shipping of 30000 and a direct refund of 1000 that `order` has not counted
- **WHEN** a goodwill refund or a return of 29500 that does not undo all goods is booked, and then a return or a cancel that does
- **THEN** the payment is completed by the first of the two, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAnUnseenDirectRefundThatCompletesGoodsThatVouchersPaidTakesBothBack`

#### Scenario: Goodwill booking: A goodwill refund is not taken as unseen

- **GIVEN** the worked order, a parked return of 50000 and a goodwill refund of 132000 that `order` decided after it
- **WHEN** the goodwill refund is booked and then the parked return, with the credit before or after
- **THEN** the voucher share and commission taken back stay 18891 and 8444
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestAGoodwillRefundIsNotCountedAsOneThatOrderHadNotSeen`
