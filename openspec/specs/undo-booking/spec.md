# undo-booking Specification

## Purpose
Says how `payment` books or refuses an undo that `order` decided: once per key, with its own parts, with voucher and commission that follow the goods, and with an answer for every change.

## Requirements

### Requirement: Payment books exactly what order decided

`payment` SHALL read `UndoDecided` from `order.events` as the only event that takes a sale back, and SHALL keep one row for each undo id. It SHALL book the parts of the event exactly or refuse the undo; it SHALL NOT apply less, and it SHALL NOT take more than the event names, also for a cancel. An undo with channel PROVIDER SHALL go back from the payment of the order; one with channel SELLER_CASH SHALL take its xu and voucher part from the platform share; a CANCEL with channel NONE SHALL void the open payment. An undo without a payment, without money, with a value of 0 or with cash alone SHALL be booked too. The amounts of an undo SHALL NOT depend on which other undos are booked. An event with an id that is booked already SHALL change nothing. A booked undo that comes again with other parts SHALL be parked, and the booking SHALL stay.

#### Scenario: Undo booking: An undo is booked once

- **WHEN** the `UndoDecided` of a return arrives twice and eight times at once, and `OrderCancelled` of another order arrives without an undo
- **THEN** the payment has one refund with the key `return:<return_id>`, one transfer is requested, one batch exists, and nothing is booked for the other order
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoIsBookedOnce`

#### Scenario: Undo booking: A cancel gives back what order decided

- **WHEN** 82396 of an order with a value of 429000 was returned, and the `UndoDecided` of its cancel over 346604 arrives twice; and on an equal order the return was refused before the same cancel
- **THEN** the first payment has one refund `cancel:<order_id>` of 346604 and reads REFUNDED; the second has the same refund and reads PARTIALLY_REFUNDED until the return is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelGivesBackWhatOrderDecided`

#### Scenario: Undo booking: An unpaid cancel moves no money

- **WHEN** `UndoDecided` with kind CANCEL and channel NONE arrives for an order with an open payment and for one without a payment
- **THEN** the first payment is void, both undos are BOOKED with NOT_COLLECTED and name no payment, and no batch and no transfer exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUnpaidCancelUndoMovesNoMoney`

#### Scenario: Undo booking: A cash return takes its share once

- **WHEN** `UndoDecided` with channel SELLER_CASH, 7106 xu and a voucher part of 10377 arrives before and after the completion of its order, each twice, and one with 50000 in cash alone
- **THEN** the first seller has one `COD_SHARE_REVERSAL` of -17483, the second has no entry, both undos are BOOKED, and no refund of a payment exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACashUndoTakesItsShareOnce`

#### Scenario: Undo booking: A record that cannot be answered is parked

- **WHEN** an `UndoDecided` has no undo id or no order id, a record does not decode, a booked undo comes again with other parts, and an undo id comes for another order than the one of its row
- **THEN** each is parked on `order.events.payment-settlement.dlq` after one attempt, nothing is written, the booking of the last one is unchanged, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestARecordThatCannotBeAnsweredIsParked`, `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestAnUndoIDOfAnotherOrderIsParked`, `contexts/payment/payment/internal/store/undo_booking_pg_test.go` `TestOneUndoIDOnTwoOrdersAtOnceKeepsTheFirstRow`

#### Scenario: Undo booking: An undo before the sale opens no debt

- **WHEN** a cash return with 7106 xu and a voucher part of 10377 is booked for an order that is never completed, and another one before the completion of its order
- **THEN** the first seller has a balance of 0 and no entry, and the second has the share and its reversal once the order is completed
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoBeforeTheSaleOpensNoDebt`

#### Scenario: Undo booking: A failed write books nothing

- **WHEN** the write of the transfer, of the row, of the batch and of the answer fails in turn
- **THEN** no row, transfer, batch, change of the payment or answer exists, and the next delivery books everything once
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_booking_pg_test.go` `TestAFailedWriteBooksNothing`

### Requirement: A goodwill refund is booked like every other undo

`payment` SHALL book an `UndoDecided` of kind GOODWILL under its `undo_id`, `rpc:<refund_id>`, like every other undo: with channel PROVIDER as a refund of the payment with source `SELLER_OR_ADMIN`, the refund id as source id and the reason `goodwill`; with channel SELLER_CASH from the platform share. Its voucher part and its commission follow the goods. Its return id SHALL be set for SELLER_CASH and empty for PROVIDER. AGORA SHALL be accepted as the bearer.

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
- **THEN** the seller has one `COD_SHARE_REVERSAL` of -4242 with the undo id as reference, and no refund of a payment exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestACashGoodwillTakesItsShareOnce`

#### Scenario: Goodwill booking: A refund that is booked after the cancel fills its own gap

- **WHEN** a goodwill refund of 20000 was refused, the cancel of the order over 409000 is booked, and the goodwill refund is asked for again
- **THEN** it is BOOKED with its 18276 dong and 1724 xu, the payment reads REFUNDED, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundAfterTheCancelFillsItsGap`

#### Scenario: Goodwill booking: An impossible goodwill refund is refused

- **WHEN** a goodwill undo has a foreign id, a value of 0, the channel NONE, a cash channel without a return id or a provider channel with one
- **THEN** each is answered REFUSED with INVALID_UNDO, nothing else is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAnImpossibleGoodwillRefundIsRefused`

### Requirement: Voucher and commission follow the goods of one undo

The platform voucher that goes back with an undo SHALL be the part that the event names. The commission that goes back SHALL be `floor(commission x goods undone / goods paid) - floor(commission x (goods undone - goods of the undo) / goods paid)` with the sums of the event, and the whole commission when goods undone reach goods paid. When vouchers paid all goods, the undo with a goods part of the voucher above 0 SHALL give back the whole commission and every other undo none. An undo of value 0 SHALL book its voucher and its commission like every other. When the undo comes before the sale, the sale SHALL bring the same batches. After every undo of an order that the seller bears and that together take its whole value and its whole voucher, the entries of the seller for the order SHALL sum to 0.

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

- **GIVEN** the worked order
- **WHEN** a later return of 132000 is booked and then the one of 50000 that was refused before, with the credit before or after
- **THEN** the later one takes 16624 of voucher and gives 7432 of commission back, the earlier one 6297 and 2814, as in the order of their decisions
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_test.go` `TestAnUndoBookedAfterALaterUndoKeepsItsParts`

#### Scenario: Undo booking: An order that vouchers paid closes with its cancel

- **WHEN** an order of 100000 with shipping 30000 and a platform voucher of 130000 is credited and its cancel arrives as `UndoDecided` with value 0
- **THEN** the voucher clawback is -130000, the commission reversal +5000 and the balance of the seller 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestACancelOfAFreeOrderClosesTheVoucher`

#### Scenario: Goodwill booking: Goods that vouchers paid stay sold

- **GIVEN** two credited orders with goods of 100000, shipping of 30000, a platform voucher of 100000 and a commission of 5000
- **WHEN** a goodwill refund of the 30000 of the first is booked, and of the second one of 29999 and then its cancel, each with the credit before and after it
- **THEN** the first has a deduction of -30000, no voucher clawback and no commission reversal, and its seller keeps 95000; the cancel of the second has -100000 and +5000, and its seller ends at 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/goodwill_test.go` `TestAGoodwillRefundLeavesTheVoucherOfKeptGoods`

#### Scenario: Undo booking: An undo of value 0 books its voucher

- **WHEN** an order with goods of 100000, shipping of 30000, a platform voucher of 100000 and a commission of 5000 has its whole shipping given back as goodwill, and then a cancel of value 0 with a voucher part of 100000 arrives
- **THEN** the cancel is BOOKED with NOTHING_TO_SEND, takes 100000 of voucher, gives 5000 of commission back, and the balance of the seller is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestAnUndoOfValueZeroBooksItsVoucher`

#### Scenario: Undo booking: Any series of undos ends at zero

- **WHEN** a random order gets returns, goodwill refunds and a cancel in a random order, some refused first and asked for again later, with the credit at a random place, every event twice and random bearers
- **THEN** every batch sums to 0, and once every undo is booked the balance of the seller is what Agora paid him and did not take back
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_property_test.go` `TestAnySeriesOfUndosEndsAtZero`

#### Scenario: Undo booking: Both stores agree

- **WHEN** random series of undos with refusals, repeats, bearers and cash states, among them cash orders without xu and voucher, are booked in the in-memory store and in Postgres, with the credit at a random place
- **THEN** after every step both have the same rows, batches, versions and answers, and the nightly comparison finds nothing once `order` has the answers
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_agreement_test.go` `TestAnySeriesBooksTheSameInBothStores`

#### Scenario: Undo booking: Sums that cannot be are refused

- **WHEN** an undo names more goods undone than paid, fewer goods undone than it takes, a goods part of the voucher above the voucher, a negative part, or a value that is not its goods plus its shipping
- **THEN** it is answered REFUSED with INVALID_UNDO, no batch is written, and the next record is handled
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_test.go` `TestSumsThatCannotBeAreRefused`

#### Scenario: Undo booking: No decision of order is refused

- **WHEN** the undos of `contracts/testdata/undo-series.json`, which the calculation of `order` decided, are booked in `payment` in the order of their decision and shuffled, with the credit at a random place
- **THEN** no undo is refused and every payment that was undone in full reads REFUNDED
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/order_seam_test.go` `TestNoDecisionOfOrderIsRefused`

### Requirement: Payment answers every undo

`payment` SHALL answer every `UndoDecided` and every `UndoMoneyRepeated` that has an undo id and an order id with one `UndoMoneyChanged` in the transaction that books or refuses it, also when no money moves. It SHALL send a further one, with a version that is one higher, in the transaction of every later change: when the sale that comes after an undo brings its batch, when the transfer is stuck, sent again, paid or paid by hand, when late money is found, and when it learns that the cash of an undo borne by AGORA is done, also when no money moves by it. An answer SHALL say whether `payment` knows that the cash is done. Every message SHALL have an event id of its own. A question about a booked undo SHALL be answered with its present state and version, and nothing SHALL be booked again.

#### Scenario: Undo answers: Every channel is answered

- **WHEN** a return through the provider, a cash return, a cash return without xu, an unpaid cancel, a cancel of a cash order and a cancel of value 0 are decided
- **THEN** each has one answer BOOKED with version 1 and the transfer state ON_THE_WAY, none, none, NOT_COLLECTED, NOT_COLLECTED and NOTHING_TO_SEND
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestEveryChannelIsAnswered`

#### Scenario: Undo answers: The sale completes an earlier answer

- **WHEN** a return of 82396 of the worked order is booked before its `OrderPaidEvent` and the event follows
- **THEN** the first answer has commission back 0 and seller net 0, and a second one with version 2 has 4638 and -88135
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestTheSaleCompletesAnEarlierAnswer`

#### Scenario: Undo answers: A question changes nothing

- **WHEN** a booked undo whose money is on its way is asked about three times
- **THEN** three more answers with the same version and different event ids go out, and refunds, batches and transfers are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestAQuestionAboutABookedUndoChangesNothing`

### Requirement: An undo that does not fit is refused with a code

`payment` SHALL refuse an undo that it cannot book exactly: with INVALID_UNDO when ids, kind, channel or parts do not fit together, NO_SETTLED_PAYMENT when the channel is PROVIDER and the order has no settled payment, SALE_MISMATCH when the value of the payment is not the value of the order in the event or another seller was credited, ABOVE_PAYMENT when money or xu are above what the payment has left, and ABOVE_RECEIPT when the money received does not cover the transfer or no receipt exists. A refused undo SHALL move no money, write no batch, charge nobody, commit its record and write one ERROR line with the undo id and the code. When its undo id comes again, also with other parts than before, it SHALL be checked from the start with the parts of the new message, and booked or refused with the next version, also when the code is the same. A fault of the database SHALL NOT be a refusal. The balance, a payout, a ban or the erasure of the seller, a release of the order, an unknown actor and the bearer SHALL never be a reason to refuse.

#### Scenario: Undo answers: Each reason has its code

- **WHEN** an undo comes for an order without a settled payment, for a payment of another value, with 1 dong more than is left, with 1 xu more than is left, and for a payment whose receipt is missing
- **THEN** the codes are NO_SETTLED_PAYMENT, SALE_MISMATCH, ABOVE_PAYMENT, ABOVE_PAYMENT and ABOVE_RECEIPT, and payment, wallet and transfers are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestEachReasonHasItsCode`

#### Scenario: Undo answers: A refused undo can be tried again

- **WHEN** a goodwill refund is refused, is asked about again without a change, and once more after its payment was repaired
- **THEN** the versions are 1, 2 and 3, the last answer is BOOKED, and one transfer and one batch exist
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestARefusedUndoCanBeTriedAgain`

#### Scenario: Undo answers: A corrected body is booked under the same id

- **WHEN** an undo was refused with INVALID_UNDO and with ABOVE_PAYMENT, and comes again under its id with parts that fit
- **THEN** it is BOOKED with the new parts and the next version, and one transfer and one batch exist
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestACorrectedUndoIsBookedUnderItsId`

#### Scenario: Undo answers: A seller without money does not stop a refund

- **WHEN** undos come for a seller whose wallet is empty, one who is banned, one with an open payout and one whose order is released
- **THEN** all are BOOKED, and the first balance is below 0
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/undo_answer_test.go` `TestTheStateOfTheSellerNeverRefusesAnUndo`

#### Scenario: Undo answers: A database fault is retried and not answered

- **WHEN** the store fails for the first two attempts of an undo
- **THEN** no REFUSED row and no answer exist before the third attempt, which books it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_booking_pg_test.go` `TestADatabaseFaultIsNotARefusal`

### Requirement: Agora pays the seller back for an undo that it bears

For an undo borne by AGORA `payment` SHALL book the same batch as for one borne by the seller, and a second one that gives the seller what the first cost him, on the account COMPENSATION. For a cash undo the cash part SHALL follow as a third batch when the cash is CASH_DONE, and never for CASH_CLOSED. It SHALL follow for every cash order that was completed, also for one without xu and voucher, whose sale has no batch; when the cash is done before the completion is read, it SHALL follow with the completion. A CANCEL with the channel NONE has no sale; its compensation SHALL be the goods of the undo plus the goods part of its voucher, which is the price of the goods after the shop discount when nothing was undone before. When an undo that the seller bears leaves nothing of the value of an order and all its goods undone, `payment` SHALL take back what it paid for goodwill refunds of that order, and SHALL pay none that is booked, or whose cash is done, later. A compensation of a cancel or of a return SHALL never be taken back. The result SHALL be the same in every order of arrival.

#### Scenario: Agora bears: A goodwill refund costs the seller nothing

- **WHEN** a goodwill refund of 20000 of the untouched worked order borne by AGORA is booked, once after and once before the credit
- **THEN** the seller has -21393 and +21393 for it, the answer after both has the seller net 0, and his balance is 456650
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestAGoodwillRefundByAgoraCostsTheSellerNothing`

#### Scenario: Agora bears: The whole order undone by the seller takes it back

- **WHEN** the same order is then cancelled by its buyer; and on an equal order the cancel is booked first and the goodwill refund after it
- **THEN** the balance of both sellers is 0, and COMPENSATION sums to 0 for both orders
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestAnOrderThatEndsTakesTheCompensationBack`

#### Scenario: Agora bears: A lost parcel leaves the seller as after the sale

- **WHEN** the worked order is cancelled with the bearer AGORA and channel PROVIDER, once untouched and once after the goodwill refund by AGORA
- **THEN** the buyer gets everything back, and both sellers keep 456650, their credit with the shipping fee that is still part of it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestALostParcelLeavesTheSellerAsAfterTheSale`

#### Scenario: Agora bears: A lost cash parcel was never a sale

- **WHEN** the same order bought cash on delivery is cancelled with the bearer AGORA and channel NONE, before any completion, twice
- **THEN** the seller has one entry of +447000, and the undo is BOOKED with the seller net 447000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestALostCashParcelPaysTheGoods`

#### Scenario: Agora bears: The cash part waits for the cash

- **WHEN** a cash goodwill refund of 20000 borne by AGORA is booked, then its cash is reported, then done, each event twice; and that of another order is closed by staff
- **THEN** the first seller has -4242 and +4242 at once and +18276 only with CASH_DONE, once, and the second never gets the cash part
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestTheCashPartWaitsForTheCash`

#### Scenario: Agora bears: The cash was done before the booking

- **WHEN** the cash of a refused undo borne by AGORA becomes CASH_DONE, and the undo is then asked about and booked
- **THEN** both compensations are booked once
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestCashThatWasDoneBeforeTheBookingIsPaid`

#### Scenario: Agora bears: A cash order without xu and voucher

- **GIVEN** three completed cash orders of 100000 without xu and voucher, each with a goodwill refund of 20000 borne by AGORA
- **WHEN** the cash of the first is done after the booking and of the second before it, and a cash return of the other 80000 borne by the seller follows on both; and on the third the return is booked before the cash of the goodwill is done
- **THEN** the first two sellers have +20000 once and then -20000, the third has no entry, the balance of each is 0, and COMPENSATION sums to 0 for each order
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestACashOrderWithoutXuAndVoucherEndsAtZero`

#### Scenario: Agora bears: The end of the cash is answered

- **WHEN** CASH_DONE of an undo borne by AGORA arrives, once after and once before the `OrderCompleted` of its order, each twice
- **THEN** one answer with the next version and `cash_done` goes out for each at the first message, and the second undo gets its cash part and one more answer with the completion
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/agora_bears_test.go` `TestTheEndOfTheCashIsAnswered`

#### Scenario: Agora bears: In the wallet of the seller

- **WHEN** staff give 20000 of the goods of an order back with Agora as the bearer
- **THEN** the buyer sees the refund, the seller sees the deductions and "Agora bù khoản hoàn", and his balance is what it was
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/undo_answers.feature` `Undo answers: Agora bears a refund and the seller keeps his money`

### Requirement: The answer follows the money

An undo whose money goes through the provider SHALL read ON_THE_WAY from its booking, STUCK when its transfer has failed for good, ON_THE_WAY again when staff send it again or the provider turns out to be paying it, PAID when the provider confirms it, and PAID_BY_HAND when staff record that. Money that settles for an order whose cancel had the channel NONE SHALL go back in full, and the undo SHALL name the first such money as late money with the state of its transfer, whichever of the money and the cancel comes first. Further money of the same order SHALL go back as money that fits no order. The state of the transfer, the undo and the answer SHALL change in one transaction.

#### Scenario: Undo answers: A stuck transfer and its ways out

- **WHEN** the provider refuses a refund ten times, a member with `refund.decide` sends it again and it is refused ten times more, and is then recorded as paid by hand
- **THEN** the answers read ON_THE_WAY, STUCK, ON_THE_WAY, STUCK and PAID_BY_HAND with the versions 1 to 5, and the nine tries before each failure sent none
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestAStuckTransferAndItsWaysOut`

#### Scenario: Undo answers: The provider paid after all

- **WHEN** a member records a FAILED refund as paid by hand while the provider is paying it
- **THEN** the call fails with `REFUND_ALREADY_PAID`, one answer ON_THE_WAY goes out, and PAID follows
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundThatTheProviderPaysIsOnItsWayAgain`

#### Scenario: Undo answers: Late money is told on the undo

- **WHEN** money arrives for a cancelled unpaid order after its undo was booked, before its undo was read, and as a settlement that won the race; and then a second payment arrives
- **THEN** each undo gets ON_THE_WAY with the late money and its payment once, `GetPayment` lists one refund of it, the money goes back in full once, no seller has an entry, and the second payment goes back without a change of the undo
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/late_money_test.go` `TestLateMoneyIsToldOnTheUndo`

#### Scenario: Undo answers: Late money and the cancel at once

- **WHEN** a receipt and the undo of the cancel are handled at the same time, 50 times
- **THEN** every run ends with one transfer of the money and an undo that names it
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/late_money_test.go` `TestLateMoneyAndTheCancelAtOnce`

#### Scenario: Undo answers: A sweep and a booking at once

- **WHEN** the sweep finishes the transfer of late money while the undo that owns it is being booked, 50 times
- **THEN** no run fails with a deadlock, and the undo ends PAID
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_booking_pg_test.go` `TestASweepAndABookingAtOnceEndPaid`

#### Scenario: Undo answers: Failed money without an undo is counted

- **WHEN** a transfer of money that fits no order and one of an undo have failed
- **THEN** the gauge `payment.unmatched_refunds_failed` is 1
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_metrics_test.go` `TestOnlyFailedMoneyWithoutAnUndoIsCounted`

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
