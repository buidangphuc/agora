## ADDED Requirements

### Requirement: A dispute and its end are told once to the people they concern

`notification` SHALL tell the seller when `order` announces a dispute, with the amount that is disputed, and SHALL say that the money of the order is held only when the event says so. It SHALL tell both parties of a ruling for the buyer: the refund through the provider, or the cash that the seller must pay. It SHALL tell both parties when a dispute is not upheld, and, when cash of the return is still owed, reported as paid or no longer owed, with its amount and that state. When the buyer has to answer a report of paid cash, his notice SHALL name the deadline of the event. It SHALL tell the seller when the buyer ends the dispute by confirming the cash. Each of these SHALL take the place of the notice that the same event would give without a dispute. The buyer SHALL get no notice about the opening of the own dispute. `notification` SHALL read disputes from `order.events` only, so that a ruling is told after it was applied.

#### Scenario: Dispute notices: Every event gives the notices of the table

- **WHEN** the table test builds `ReturnChanged`, `UndoDecided` and `UndoProgressed` in every stage, with every previous stage and actor, with and without held money, and with each party as the one who acted or who is erased
- **THEN** reader, code from 130 to 137, parameters, type MONEY and link are those of the table of `dispute-contract`, and an event that the table does not name gives the notices of `undo-feedback-contract`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestEveryDisputeEventGivesTheNoticesOfTheTable`

#### Scenario: Dispute notices: A ruling is not told as an accepted refund

- **WHEN** a ruling gives back 100000 dong and 5000 xu of an order paid online, and a ruling decides a cash return of 70000 dong and 5000 xu
- **THEN** the first buyer has code 131 with 100000 and 5000 xu and its seller 132 with 105000, the second buyer 133 with 70000 and 5000 xu and its seller 134 with 70000, and nobody has 106, 107, 108 or 109
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestARulingReplacesTheNoticeOfARefund`

#### Scenario: Dispute notices: A lost dispute repeats no earlier notice

- **WHEN** a dispute about a rejection, one about reported cash and one about owed cash of 50000 are ruled for the seller, and staff reject a fourth about owed cash of 70000 and a fifth whose cash of 90000 was reported during the dispute
- **THEN** each buyer has code 135 and each seller 136, the first two without amount and state, the third with 50000 and CASH_CLOSED, the fourth with 70000 and SELLER_OWES, the fifth with 90000 and SELLER_SAYS_PAID, only the fifth buyer has a deadline, which is that of the event, and nobody has 105, 108, 110, 114 or 115 from these events
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestTheEndOfADisputeRepeatsNoEarlierNotice`

#### Scenario: Dispute notices: Held money is named only when order says so

- **WHEN** a rejected return is disputed for an order paid online whose event says that its money is held, for one paid online that was released before, and for one in cash, and the cash of a fourth order is disputed
- **THEN** each seller has code 130 with the disputed amount, only the first has the parameter `order_money_held`, and it is true
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestHeldMoneyIsNamedOnlyWhenOrderSaysSo`

#### Scenario: Dispute notices: A dispute is told once from its opening to its end

- **WHEN** each of the nine courses of the design of change `notices-of-disputes` arrives, from a rejection or a cash to the end of its dispute, with each event delivered twice
- **THEN** buyer and seller have exactly the codes of the course in its order, and the buyer who confirms the cash during a dispute has none about it while the seller has 130 and 137
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_pg_test.go` `TestADisputeIsToldOnceFromOpeningToEnd`

#### Scenario: Dispute notices: Both parties hear of a ruling or none

- **WHEN** storing the notice of the seller about a ruling on cash fails, and the event is delivered again
- **THEN** the first delivery stored neither notice nor mark, and in the end the buyer has one notice with code 133 and the seller one with 134
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_pg_test.go` `TestBothReadersOfARulingOrNone`

#### Scenario: Dispute notices: A ruling tells no erased person

- **WHEN** a ruling on cash arrives for a seller who was erased a moment ago, and one for a seller whose account the event marks as erased and whose hash is purged
- **THEN** no notice is stored for either seller, each buyer has code 133, both events are acknowledged, and no log line holds an id of a person
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_pg_test.go` `TestARulingTellsNoErasedPerson`

#### Scenario: Dispute notices: The events of order reach their readers

- **WHEN** the handler reads the golden files of `order` for a rejection, for the opening and the end of a dispute about a claim and about cash, for a dispute rejected after a late report of the cash, and for a ruling on cash and on a claim
- **THEN** the buyer and the seller have the codes of the table, and a golden file that the test does not name fails it
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_golden_test.go` `TestTheGoldenDisputesOfOrderReachTheirReaders`

## MODIFIED Requirements

### Requirement: Each stage tells the people it concerns

`notification` SHALL build the notices of a claim, a refund and a cancel from the stage in `ReturnChanged`, `UndoDecided` and `UndoProgressed`, by the table of the design of change `undo-feedback-contract` with the rows that the design of change `return-lines-contract` changes, and by the table of the design of change `dispute-contract`, which goes before both. Each fact SHALL have one event that tells it. A notice SHALL be a code with parameters and hold no sentence and no typed text. The amounts and the deadline SHALL be those of the event; `notification` SHALL compute none. A stage that is unset or not in the table SHALL give no notice and no error.

#### Scenario: Money notices: Every event gives the notices of the table

- **WHEN** the table test builds every status of a claim, every kind of undo in every stage, every reason of a cancel, for an order paid online, one in cash, one that vouchers paid and an online one that was never paid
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

### Requirement: A notice of a claim says what comes back

The seller SHALL be told of a new return of goods with the number of its units, and of a claim without goods with a code of its own that says so. The notices to the seller about a decided return of goods, those of a ruling among them, SHALL name its units and ask what can be sold again. A notice SHALL name no product. When a claim gives back neither money nor xu, the buyer SHALL be told that it is accepted and that nothing more is paid back, once for a return of goods that vouchers paid, and again at the decision when the approval had named an amount. He SHALL get no notice that lacks its amount. An event without lines and without a kind SHALL give the notice of a return without a number.

#### Scenario: Return notices: The seller knows whether goods come

- **WHEN** a return of two units of one product and one of another is asked for, a claim of 20000 for a damaged unit without goods, and a claim from before without a kind
- **THEN** the first seller has code 9 with 3 units, the second code 120 with the amount and the reason and without units, the third code 9 without units, and no parameter holds the name of a product
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestTheSellerKnowsWhetherGoodsCome`

#### Scenario: Return notices: A return that gives nothing is told once

- **WHEN** a return of goods that vouchers paid is asked for, approved by the timer and decided, every event twice
- **THEN** the buyer has one notice 121 and none of 103 and 106, and no notice is stored without an amount that its text needs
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

#### Scenario: Dispute notices: A ruling asks the seller for the goods

- **WHEN** a ruling with returned lines gives a refund through the provider, and one makes the seller owe cash
- **THEN** the sellers have 132 and 134 with the units of the lines, and the buyers no units
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/dispute_notices_test.go` `TestARulingAsksTheSellerForTheGoods`
