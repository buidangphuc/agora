## ADDED Requirements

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
