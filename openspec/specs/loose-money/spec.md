# loose-money Specification

## Purpose
Money that reached Agora and fits no order, and how `payment` tells its buyer from the arrival to the return, once for each step and never after his account is erased.

## Requirements

### Requirement: Money that fits no order is told from its arrival to its return

When `payment` stores received money that fits no order, it SHALL write `UnmatchedMoneyChanged` with version 1 and the state ON_THE_WAY in the same transaction as the row and its transfer. It SHALL write the next version in the transaction of each later change: STUCK when the transfer has failed for good, ON_THE_WAY when it is sent again or the provider turns out to be paying it, PAID when the provider confirms it, and PAID_BY_HAND when staff record it with a bank reference. A try that will be repeated SHALL change no version and write no event. The event SHALL name the buyer who started the payment, its method, the amount and the reason. It SHALL name the order when the money was for one order, and none when the payment was for several and the whole of it goes back.

#### Scenario: Loose money: A wrong amount goes back

- **WHEN** 1001 dong arrive for a payment of 1000 for one order, the same callback arrives ten times more, and the provider then confirms the return
- **THEN** there are two events for the money, version 1 with ON_THE_WAY and version 2 with PAID, both with the buyer, the order, 1001 and WRONG_AMOUNT
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestAWrongAmountIsToldUntilItIsBack`

#### Scenario: Loose money: The ways out of a stuck return

- **WHEN** the provider refuses the return ten times, a member with `refund.decide` sends it again and it is refused ten times more, and it is then recorded as paid by hand; and in another case the provider is paying it when staff record it by hand
- **THEN** the first has the versions 1 to 5 with ON_THE_WAY, STUCK, ON_THE_WAY, STUCK and PAID_BY_HAND and none for the nine tries before each failure, and the second has ON_THE_WAY after STUCK and then PAID
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestTheWaysOutOfAStuckReturnAreTold`

#### Scenario: Loose money: The order is named only when it is known

- **WHEN** a payment for two orders is paid twice, and in another case one of its two orders is no longer waiting for a payment when the money arrives
- **THEN** the event of the second payment names no order and the whole amount, and that of the other case names the one order and its part
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestTheOrderOfLooseMoneyIsNamedOnlyWhenItIsKnown`

#### Scenario: Loose money: Row and event are stored together

- **WHEN** the write to the outbox fails while a receipt with a wrong amount is applied, and later while its transfer ends
- **THEN** the first leaves no row, no transfer and an open receipt, the second leaves the transfer and its version as they were, and the next sweep of each does it with one event
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestLooseMoneyAndItsEventAreStoredTogether`

### Requirement: Nobody is told twice, and nobody by guess

`payment` SHALL write no `UnmatchedMoneyChanged` for money of an unknown payment, because its payer is not known. It SHALL write none for the oldest receipt of a payment whose order was cancelled, at any state, because the cancel tells that money. Every further receipt of such a payment SHALL be told. Which receipt is the oldest SHALL follow the order in which the receipts were stored, whatever the order in which their transactions began. The transfer of an undo SHALL give no such event.

#### Scenario: Loose money: Late money of a cancel is told once

- **WHEN** two payments for one cancelled order arrive, both after its cancel was booked, both before it was read, and one before and one after, and both go back
- **THEN** in each case the undo names the first of them and its answers tell its way back, and `UnmatchedMoneyChanged` exists for the second only, with ORDER_CANCELLED and the order
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestLateMoneyOfACancelIsToldOnce`

#### Scenario: Loose money: Two receipts and a cancel at once

- **WHEN** two receipts of one cancelled order and the undo of its cancel are handled at the same time, 50 times
- **THEN** in every run the undo names one of the two transfers, and the events are about the other one
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestTwoReceiptsAndACancelAtOnce`

#### Scenario: Loose money: Money of an unknown payment tells nobody

- **WHEN** money arrives for an attempt that does not exist, and its return fails for good
- **THEN** the row and its transfer are in the list of staff, and no event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestMoneyOfAnUnknownPaymentTellsNobody`

#### Scenario: Loose money: The refund of an undo is not loose

- **WHEN** the transfer of a booked return fails for good, is sent again and arrives
- **THEN** the undo is answered each time, and there is no `UnmatchedMoneyChanged`
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/loose_money_test.go` `TestTheRefundOfAnUndoIsNotLoose`
