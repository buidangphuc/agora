# money-notices Specification

## Purpose
Says which notice about a cancel, a return or a refund goes to whom, and when nobody is told.

## Requirements

### Requirement: Each stage tells the people it concerns

`notification` SHALL build the notices of a claim, a refund and a cancel from the stage in `ReturnChanged`, `UndoDecided` and `UndoProgressed`, by the table of the design of change `undo-feedback-contract` with the rows that the design of change `return-lines-contract` changes. Each fact SHALL have one event that tells it. A notice SHALL be a code with parameters and hold no sentence and no typed text. The amounts and the deadline SHALL be those of the event; `notification` SHALL compute none. A stage that is unset or not in the table SHALL give no notice and no error.

#### Scenario: Money notices: Every event gives the notices of the table

- **WHEN** the table test builds every status of a claim with goods and without, every kind of undo in every stage, every reason of a cancel, for an order paid online, one in cash, one that vouchers paid and an online one that was never paid
- **THEN** reader, code, parameters, type and link are those of the table, nobody gets two notices for one event, and a stage that the table does not name fails the test
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestEveryUndoEventGivesTheNoticesOfTheTable`

#### Scenario: Money notices: One decision is told once

- **WHEN** the refund of a return is decided by the timer and its `UndoDecided` and `ReturnChanged` arrive, each twice
- **THEN** the buyer and the seller have one notice each, from `UndoDecided`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestOneDecisionIsToldOnce`

#### Scenario: Money notices: Both notices or none

- **WHEN** storing the notice of the seller fails and the event is delivered again
- **THEN** the first delivery stored neither notice nor mark, and in the end each reader has one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestBothNoticesOrNone`

#### Scenario: Money notices: An event from before has no stage

- **WHEN** an `UndoDecided`, a `ReturnChanged` and an `UndoProgressed` without a stage arrive, and one with a stage that this version does not know
- **THEN** each is acknowledged, no notice is stored and nothing goes to the dead-letter topic
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestAnEventWithoutAStageTellsNobody`

### Requirement: Whoever acted is not told

A party SHALL get no notice about an event that says that this party acted, in whatever role. The other party SHALL still be told. Acts of the timer, of staff who are no party, of a ban and of a ruling SHALL tell both parties where the table names both.

#### Scenario: Money notices: The clicker hears nothing

- **WHEN** a refund is decided by the seller, by staff, by a member of staff who is the seller, and by the timer, and an order is cancelled by its buyer and by staff
- **THEN** the seller is not told of the first and the third refund and gets one notice for each of the others, and the buyer is not told of the own cancel and gets one for the cancel by staff
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestTheClickerHearsNothing`

### Requirement: A cancel tells what happens to money and goods

The buyer SHALL be told of a cancel that somebody else made, with its reason, and one of these: that nothing was charged (cash, or paid by vouchers), that no payment was received and one that was sent comes back (never paid online), that earlier refunds already took all, or what will be given back. The seller SHALL be told of the cancel of every order that he was told about. A cancel by a parcel SHALL keep its codes 27 and 28 as the only notices of the decision. No notice SHALL name the ban of a seller as the reason, or an amount for money that was never collected.

#### Scenario: Money notices: An unpaid cancel names no money

- **WHEN** a cash-on-delivery order of 392000 dong and 37000 xu is cancelled by staff, and an online order expires unpaid
- **THEN** the first buyer has code 100 with 37000 xu and without an amount, the second code 118 without both, the seller of the first has code 102, and the seller of the second has no notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestAnUnpaidCancelNamesNoMoney`

#### Scenario: Money notices: A cancel after a full refund does not deny the payment

- **WHEN** a paid shipped order that was given back in full is cancelled by staff, and another by a returned parcel
- **THEN** the first buyer has code 116 and its seller 102, the second buyer code 27 without an amount and without xu, and nobody has code 100 or 101
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestACancelAfterAFullRefundDoesNotDenyThePayment`

#### Scenario: Money notices: The cancel notice names what is left

- **WHEN** 20000 of a paid order of 392000 dong and 37000 xu was given back and the order is then cancelled because its seller is banned
- **THEN** the buyer has code 101 with 373724 dong and 35276 xu, and neither notice says that the seller is banned
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestTheCancelNoticeNamesWhatIsLeft`

#### Scenario: Money notices: A cancel by a parcel is told once

- **WHEN** a cancel with each of the four parcel reasons arrives, with the closed claim of the same order before it
- **THEN** the buyer has code 27 and the seller 28, both of the type MONEY, and there is no other notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestACancelByAParcelIsToldOnce`

### Requirement: Later stages are told as they are reached

The buyer SHALL be told when the seller reports the cash as paid, when the money arrived, with a notice of its own when staff paid it by hand, once per undo when money came after the cancel and goes back, whatever its first stage is, and once per undo when a refund is delayed, whether `payment` refused it or the transfer is stuck. When staff close a cash without a payment, both parties SHALL be told. A repeat by staff SHALL tell nobody that a refund was accepted a second time.

#### Scenario: Money notices: A delay is told once

- **WHEN** an undo is refused, asked again, booked, stuck, on its way, stuck again and paid
- **THEN** the buyer has one notice about the decision, one about the delay and one that names the money that arrived, and the seller only the one about the decision
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestADelayIsToldOnce`

#### Scenario: Money notices: Late money is explained before a delay

- **WHEN** the late money of an unpaid cancel is refused with ABOVE_RECEIPT, asked again, booked and on its way, stuck and then paid; that of another is on its way at once; and that of a third is first heard of as paid
- **THEN** the first buyer has 113 without an amount, then 111 and 112, one each, the second 113 with the amount, and the third only 112
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestLateMoneyIsExplainedBeforeADelay`

#### Scenario: Money notices: Money paid by hand has its own notice

- **WHEN** a stuck refund of an order paid with an e-wallet is paid by hand with a bank reference
- **THEN** the buyer has code 117 with the amount and without a payment method, and not code 112
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestMoneyPaidByHandHasItsOwnNotice`

#### Scenario: Money notices: An answer that skips a stage

- **WHEN** the first `UndoProgressed` of an undo already says MONEY_PAID
- **THEN** the buyer has the notice that the money arrived and none about its way
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestAnAnswerThatSkipsAStage`

### Requirement: A notice about money cannot be switched off

Every notice of a claim, a refund, a cancel, a payout, a wallet or money that fits no order SHALL have the type MONEY, and `notification` SHALL store it whatever the preferences of the reader say. `UpdateNotificationPrefs` SHALL refuse to switch MONEY off with `INVALID_ARGUMENT` and store nothing.

#### Scenario: Money notices: A stored switch has no effect

- **WHEN** the stored preferences of a buyer have ORDER and MONEY off, and a refund and a shipped order arrive, and those of a seller are the same and a failed payout arrives
- **THEN** the notices about the refund and the payout are stored and the one about the shipping is not
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/prefs_gate_test.go` `TestAStoredSwitchDoesNotStopMoney`

#### Scenario: Money notices: Switching off is refused

- **WHEN** a user sends preferences with MONEY false and CHAT false
- **THEN** the call fails with `INVALID_ARGUMENT` and CHAT stays on
- **VERIFIED BY**: `contexts/messaging/notification/internal/rpc/rpc_test.go` `TestMoneyCannotBeSwitchedOff`

### Requirement: A notice of a claim says what comes back

The seller SHALL be told of a new return of goods with the number of its units, and of a claim without goods with a code of its own that says so. The notices to the seller about a decided return of goods SHALL name its units. A notice SHALL name no product. When a claim gives back neither money nor xu, the buyer SHALL be told that it is accepted and that nothing more is paid back, once for a return of goods that vouchers paid, and again at the decision when the approval had named an amount. He SHALL get no notice that lacks its amount. An event without lines and without a kind SHALL give the notice of a return without a number.

#### Scenario: Return notices: The seller knows whether goods come

- **WHEN** a return of two units of one product and one of another is asked for, a claim of 20000 for a damaged unit without goods, and a claim from before without a kind
- **THEN** the first seller has code 9 with 3 units, the second code 120 with the amount and the reason and without units, the third code 9 without units, and no parameter holds the name of a product
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestTheSellerKnowsWhetherGoodsCome`

#### Scenario: Return notices: A return that gives nothing is told once

- **WHEN** a return of goods that vouchers paid is asked for, approved by the timer and decided, every event twice, and another one is decided by a ruling without an approval
- **THEN** each buyer has one notice 121 and none of 103 and 106, and no notice is stored without an amount that its text needs
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_pg_test.go` `TestAReturnThatGivesNothingIsToldOnce`

#### Scenario: Return notices: An amount that is gone is told

- **WHEN** a return worth 82396 is approved with its amount, a goodwill refund and another return take all of the goods, and the first is then decided with the value 0 and the asked value 82396; and a return of goods that vouchers paid is approved with the shipping of 30000, a goodwill refund gives the shipping, and the return is then decided with the value 0 and the asked value 30000
- **THEN** the buyers have 103 with 82396 and with 30000 and then 121, and the sellers 107 with the amount 0
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestAnAmountThatIsGoneIsTold`

#### Scenario: Return notices: The units stand with the decision

- **WHEN** a return of two units is decided by staff, once paid online and once in cash, and a claim without goods is decided beside them
- **THEN** the sellers have 107 and 109 with 2 units, and 107 without units for the last one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestTheUnitsStandWithTheDecision`

#### Scenario: Return notices: What order sends reaches its readers

- **WHEN** the golden files of a new, an approved and a decided return of `order` are delivered
- **THEN** each gives the notices of the table with the units of the file, and a golden file that the test does not know fails it
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_golden_test.go` `TestTheGoldenClaimsOfOrderReachTheirReaders`
