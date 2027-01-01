## ADDED Requirements

### Requirement: Each fact about a wallet or loose money tells its one reader

`notification` SHALL build the notices of payouts, released orders, debts, corrections and money that fits no order from `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged`, by the table of the design of change `notices-of-seller-money`. An event SHALL give at most one notice, for the reader that it names. A notice SHALL be a code with parameters and a link, and SHALL hold no sentence, no bank reference and no account. The amount SHALL be the one of the event, without its sign for money that was taken. An event of another type, and a state, change or version that the table does not name, SHALL be acknowledged and tell nobody.

#### Scenario: Payment notices: Every event gives the notice of the table

- **WHEN** the table test builds every status of a payout, every change of a balance with an amount above and below 0, and every state of loose money in the versions 1 to 5, each with and without an order
- **THEN** reader, code, parameters, type, audience and link are those of the table, a missing order or reason of a correction leaves its parameter unset, and a value of an enum that the table of the test does not name fails the test
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_test.go` `TestEveryPaymentEventGivesTheNoticeOfTheTable`

#### Scenario: Payment notices: What payment writes is what is read

- **WHEN** the consumer reads each golden file that the producer test of `payment` keeps
- **THEN** each of the three new types gives the notice of the table to the reader in its payload, `UndoMoneyChanged` gives none, and a golden file that the test does not know, or a missing one for a payout, a released order, a debt, a correction or loose money, fails the test
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_golden_test.go` `TestTheGoldenEventsOfPaymentReachTheirReaders`

#### Scenario: Payment notices: The consumer reads what payment produces

- **WHEN** the event types that the Go code of `notification` names are compared with the contracts and with the code of the producers
- **THEN** `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged` are among them, each is a message of the contract, and `payment` builds each
- **VERIFIED BY**: `contracts/event_types_contract_test.go` `TestEveryEventTypeInCodeNamesAContractMessageWithAProducer`

#### Scenario: Payment notices: No code is left without a writer

- **WHEN** the codes of the contract are compared with the codes that the handlers write
- **THEN** the codes 150 to 158 and 160 to 163 are all written, and no list of exceptions names one of them
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/audience_test.go` `TestEveryCodeIsWritten`

### Requirement: A fact about a wallet or loose money is told once

`notification` SHALL store the notice and the mark of the event id in one transaction. Money that goes back SHALL be announced only by the event with version 1, and its delay only by the one with version 2, so that a retry by staff tells nothing again.

#### Scenario: Payment notices: An event that comes twice

- **WHEN** a payout that was approved, paid and then returned by the bank arrives as three events, each twice
- **THEN** the seller has three notices, 150, 151 and 152 in this order, the last with RETURNED_BY_BANK
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_pg_test.go` `TestAPaymentEventIsToldOnce`

#### Scenario: Payment notices: A retry by staff is silent

- **WHEN** loose money is on the way, stuck, on the way again, stuck again and then paid, as the versions 1 to 5
- **THEN** the buyer is told 160, 163 and 161 and nothing for the versions 3 and 4, and a second item that arrives at once gives 160 and 161
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_test.go` `TestARetryOfATransferIsToldOnce`

#### Scenario: Payment notices: A failed write is retried

- **WHEN** storing the notice of a failed payout fails once and the event is delivered again
- **THEN** the first delivery leaves neither notice nor mark, and in the end the seller has one notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_pg_test.go` `TestAFailedNoticeOfAPayoutIsRetried`

### Requirement: Nobody is told who decided, is erased or is unknown

A seller who decided about the own payout as a member of staff SHALL get no notice of it. Before a notice is stored, `notification` SHALL check under the lock of the eraser whether the reader was erased, and SHALL then store none. An event without a reader SHALL be acknowledged with a warning. An event whose payload cannot be read, or a released order without its id, SHALL go to the dead letters. No log line SHALL hold the id of a person, an order or a payout.

#### Scenario: Payment notices: A seller who is staff decides about the own payout

- **WHEN** each status of a payout arrives with `actor_is_seller` set
- **THEN** nobody is told and each event is acknowledged
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_test.go` `TestASellerWhoDecidesHearsNothing`

#### Scenario: Payment notices: A reader who was erased

- **WHEN** a seller and a buyer are erased and an event for each arrives afterwards, and in another case 20 events each arrive at the same moment as the erasure of their reader
- **THEN** no erased person has a notice in the end, every event is acknowledged, a seller who was not erased is still told, and no log line holds an id
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_pg_test.go` `TestAnErasedReaderOfPaymentGetsNoNotice`

#### Scenario: Payment notices: Nobody to tell

- **WHEN** loose money without a buyer and a payout without a seller arrive
- **THEN** both are acknowledged, nothing is stored but the mark, and the log has one warning for each with the event type and no id
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_test.go` `TestAPaymentEventWithoutAReaderIsAcknowledged`

#### Scenario: Payment notices: A broken event is not retried

- **WHEN** a payload that is no `PayoutChanged`, an envelope without an event id and a released order without its order id arrive
- **THEN** each fails as permanent at the first attempt and stores nothing
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/payment_notices_test.go` `TestABrokenPaymentEventIsPermanent`
