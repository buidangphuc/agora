# undo-booking Specification

## Purpose
Says how `payment` books an undo that `order` decided: once per key, with its own parts, and with voucher and commission that follow the goods.

## Requirements

### Requirement: Payment books a decided undo once

`payment` SHALL read `UndoDecided` from `order.events` and book it under its `undo_id`, which is the refund key of today: a CANCEL with channel PROVIDER refunds what is left of the payment, a RETURN with channel PROVIDER refunds its value, a RETURN with channel SELLER_CASH takes its xu and voucher part from the platform share, and a CANCEL with channel NONE voids the open payment. An event with a key that is booked already SHALL change nothing, whether `UndoDecided` or the older event with the same key came first.

#### Scenario: Undo booking: The old and the new event refund once

- **WHEN** `UndoDecided` and `ReturnRefunded` of one return arrive, each twice, in both orders
- **THEN** the payment has one refund with the key `return:<return_id>`, one transfer is requested and one `PaymentRefunded` is written
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestTheOldAndTheNewEventRefundOnce`

#### Scenario: Undo booking: A cancel gives back all that is left

- **WHEN** 82396 of an order with a value of 429000 was returned, and `UndoDecided` and `OrderCancelled` of its cancel arrive
- **THEN** one refund `cancel:<order_id>` of 346604 exists and the payment reads REFUNDED
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelUndoGivesBackAllThatIsLeft`

#### Scenario: Undo booking: An unpaid cancel moves no money

- **WHEN** `UndoDecided` with kind CANCEL and channel NONE arrives for an order with an open payment, for one without a payment, and for one whose payment was settled meanwhile
- **THEN** the first payment is void, nothing is written for the second, and the third is refunded in full once
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUnpaidCancelUndoMovesNoMoney`

#### Scenario: Undo booking: A cash return takes its share once

- **WHEN** `UndoDecided` with channel SELLER_CASH, 7106 xu and a voucher part of 10377 arrives before and after the completion of its order, and `CodPlatformShareReversed` of the same return follows
- **THEN** the seller has one `COD_SHARE_REVERSAL` of -17483 and no refund of a payment exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACashUndoTakesItsShareOnce`

#### Scenario: Undo booking: An impossible event is parked

- **WHEN** an `UndoDecided` has no id, no order, no seller, a negative part, parts that do not add up to its value, a return through the provider above its asked value, or a kind and channel that do not fit
- **THEN** it is parked on `order.events.payment-settlement.dlq`, nothing is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnImpossibleUndoIsParked`

### Requirement: Voucher and commission of an undo follow the goods

For a refund booked from `UndoDecided`, `payment` SHALL store the goods value of the order, the goods and the voucher undone so far, the value undone according to `order` (`before_value + value`) and whether all goods are undone with the refund. The commission that has gone back after it SHALL be `floor(commission x goods / goods paid)`, and the platform voucher share the sum named by the event, where `goods` is the goods undone named by the event plus the refunded value of the payment that the value undone does not contain, counted at most up to the sum of the refunds that `payment` decided itself (`SELLER_OR_ADMIN`), and `goods` is at most the goods paid. When there is such a part, the voucher share SHALL be at least `floor(share x goods / goods paid)` and at most the whole share. For an order without goods paid, the commission goes back when all goods are undone and the voucher share is the sum named by the event. Each entry SHALL be the difference to what earlier refunds of the payment took back, and never negative. A refund that completes the value of the payment SHALL take back the rest of both. A refund of value 0 is the exception: unless it is the cancel of an order with a value of 0, it SHALL book no entry, and the next refund of a value closes the difference.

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
