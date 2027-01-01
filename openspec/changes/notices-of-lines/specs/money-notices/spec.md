## MODIFIED Requirements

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

## ADDED Requirements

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
