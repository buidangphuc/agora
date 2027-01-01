## ADDED Requirements

### Requirement: An order names the stage of everything that takes it back

`order.proto` SHALL define `UndoStage` with the 16 stages of the design of change `undo-feedback-contract`, and `OrderService.ListOrderUndos`, which answers for one order each claim, cancel and goodwill refund as an `OrderUndo` with its stage, the time that the stage names, the money and the xu that go back, the reasons as enums, whether staff paid the money by hand, whether its parts could not be calculated, and the actions that the caller may take. `UndoStage` SHALL have no value for a state that no code can write yet. The comment of the RPC SHALL name who may call it, and the comments of `OrderUndo` which fields only the seller and staff, and only staff, get.

#### Scenario: Stage contract: The stages and the list have fixed names and numbers

- **WHEN** the descriptor test reads `UndoStage`, `UndoAction`, `OrderUndo` and the request and response of `ListOrderUndos`
- **THEN** every value and field has the name, number and type of the design
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheStagesHaveFixedNamesAndNumbers`

#### Scenario: Stage contract: No stage is ahead of the code

- **WHEN** the descriptor test looks for a stage of an open dispute, of goods on their way back or of a debt
- **THEN** there is none, and the comment of the enum names the steps that add the first two; a value without a row in the table of the design fails the test
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestNoStageIsAheadOfTheCode`

### Requirement: A refund can be quoted before it is asked for

`OrderService.QuoteUndo` SHALL take an order and exactly one of a new return by amount, a claim, a goodwill refund and a cancel, and SHALL answer the parts of that refund, its channel and what is left of goods and shipping. The comment SHALL say that it writes and holds nothing, that the decision can differ, and which reasons it fails with.

#### Scenario: Stage contract: The quote has fixed names and numbers

- **WHEN** the descriptor test reads `QuoteUndoRequest`, its four cases and `QuoteUndoResponse`
- **THEN** they have the names, numbers and types of the design, and the request does not name a buyer, a seller or a bearer
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheQuoteHasFixedNamesAndNumbers`

### Requirement: Staff read their work from queues

`OrderService.ListUndoWork` SHALL take a queue of `UndoQueue` and a page, and SHALL answer rows with the time since when each is in the queue and whether it is late, and for each queue that the caller may open the count and the oldest time. The comment SHALL name the permission of each queue. `StaffReturnRow` SHALL carry the claim as an `OrderUndo`.

#### Scenario: Stage contract: The queues have fixed names and numbers

- **WHEN** the descriptor test reads `UndoQueue`, `UndoWork`, `UndoQueueCount`, the request and response of `ListUndoWork` and field 3 of `StaffReturnRow`
- **THEN** each has the name, number and type of the design, and the comment of the RPC does not leave out a queue
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheQueuesHaveFixedNamesAndNumbers`

### Requirement: A rejection names its reason by a code

`ReturnRejectReason` SHALL hold the reasons for which a return is refused. `DecideReturnRequest.reject_reason` SHALL carry it, with the comment that it is required for REJECT and refused for every other decision. `ReturnChanged` and `OrderUndo` SHALL carry it too. There SHALL be no field for typed text about a rejection.

#### Scenario: Stage contract: The reason of a rejection is an enum everywhere

- **WHEN** the descriptor test reads the enum, field 3 of `DecideReturnRequest`, field 18 of `ReturnChanged` and field 18 of `OrderUndo`
- **THEN** all three fields have the type `ReturnRejectReason`, and none of the three messages has a field for a rejection in words, which is not allowed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestARejectionNamesItsReasonByACode`

### Requirement: The events of an undo carry its stage

`UndoDecided`, `ReturnChanged` and `UndoProgressed` SHALL carry the stage, the time that the stage names, whether the person who acted is the buyer or the seller of the order, and whether the account of either was erased. `UndoProgressed` SHALL also carry the stage before, a version that rises with every change of stage, the channel and the actor; `UndoDecided` and `UndoProgressed` the payment method of the order; `ReturnChanged` of an approval the money and the xu as the refund would be then. None of the three SHALL carry the id of the person who acted, or typed text.

#### Scenario: Stage contract: The new fields have fixed names and numbers

- **WHEN** the descriptor test reads the fields 32 to 39 of `UndoDecided`, 14 to 22 of `ReturnChanged` and 11 to 21 of `UndoProgressed`
- **THEN** each has the name, number and type of the design, and no earlier field changed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheEventsCarryTheStage`

#### Scenario: Stage contract: An event does not name who acted

- **WHEN** the descriptor test walks the string fields of the three events
- **THEN** each is an id of an undo, a return, an order, a buyer or a seller, or the currency of `UndoDecided`, and none is an actor, a note or a text
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheEventsNameNoActorAndNoText`

### Requirement: An undo says whether it closes the goods

`UndoDecided.closes_goods` SHALL be true for the undo after which no goods of the order count as sold, when they still did before it, and false for every other. Its comment SHALL say that at most one undo of an order has it, and that `all_goods_undone` does not tell this.

#### Scenario: Stage contract: The flag for the goods is a field of its own

- **WHEN** the descriptor test reads field 39 of `UndoDecided` and the comments of the fields 26 and 39
- **THEN** it is a bool with the name `closes_goods`, its comment says "at most one undo of an order", and field 26 is not changed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestAnUndoSaysWhetherItClosesTheGoods`

## MODIFIED Requirements

### Requirement: A return is decided and its cash is followed by name

`OrderService` SHALL define `DecideReturn` with the decisions approve, reject and refund now, and `ReportCashPaid`, `ConfirmCashReceived` and `CloseCashClaim`, each named by the return. No request of these RPCs SHALL carry an amount or a target status. A rejection names its reason by a code.

#### Scenario: Undo contract: A decision cannot name an amount

- **WHEN** the descriptor test reads the requests of the four RPCs
- **THEN** they hold a return id, a `ReturnDecision` with a `ReturnRejectReason` and, for `CloseCashClaim`, a note, and no integer field and no `ReturnStatus`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestADecisionNamesNoAmount`

### Requirement: A claim and its cash travel in two events

`order.proto` SHALL define `ReturnChanged` with the ids, the new and the previous status, the kind, the actor, the reason code and the amounts of a return, and `UndoProgressed` with the ids, the new and the previous state of the money, the money that goes back and the xu of an undo. Neither SHALL carry typed text. `OrderReturnsClosed` SHALL say whether all goods of the order were undone. `OrderReturn` SHALL carry its kind.

#### Scenario: One decider contract: The new events have fixed names and numbers

- **WHEN** the descriptor test reads `ReturnChanged`, `UndoProgressed`, `ReturnKind`, field 4 of `OrderReturnsClosed` and field 18 of `OrderReturn`
- **THEN** each has the name, number and type of the designs of the changes `one-decider-contract` and `undo-feedback-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheClaimEventsHaveFixedNamesAndNumbers`

#### Scenario: One decider contract: The new events do not carry typed text

- **WHEN** the descriptor test looks for a field for a note, a reason in words, an address or a phone number in both events
- **THEN** there is none, and every set of values is an enum
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNewEventsCarryNoTypedText`

#### Scenario: One decider contract: No number of another branch is taken

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads `CancelReason`, `UndoActor`, `Order` and `OrderShipped`
- **THEN** nothing earlier is changed or missing, and the values 9 to 12 of `CancelReason`, the value 7 of `UndoActor`, field 34 of `Order` and the fields 7 to 14 of `OrderShipped` are free or hold the names of logistics
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNumbersOfLogisticsStayFree`
