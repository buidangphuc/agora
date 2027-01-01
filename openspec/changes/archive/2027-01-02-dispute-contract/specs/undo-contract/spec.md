## MODIFIED Requirements

### Requirement: A claim and its cash travel in two events

`order.proto` SHALL define `ReturnChanged` with the ids, the new and the previous status, the kind, the actor, the reason code, the amounts and the returned lines with their units of a return, and `UndoProgressed` with the ids, the new and the previous state of the money, the money that goes back and the xu of an undo. Neither SHALL carry typed text or the title of a product. `OrderReturnsClosed` SHALL say whether all goods of the order were undone. `OrderReturn` SHALL carry its kind.

#### Scenario: One decider contract: The new events have fixed names and numbers

- **WHEN** the descriptor test reads `ReturnChanged`, `UndoProgressed`, `ReturnKind`, field 4 of `OrderReturnsClosed` and field 18 of `OrderReturn`
- **THEN** each has the name, number and type of the designs of the changes `one-decider-contract`, `undo-feedback-contract` and `dispute-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheClaimEventsHaveFixedNamesAndNumbers`

#### Scenario: One decider contract: The new events do not carry typed text

- **WHEN** the descriptor test looks for a field for a note, a reason in words, an address or a phone number in both events
- **THEN** there is none, and every set of values is an enum
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNewEventsCarryNoTypedText`

#### Scenario: One decider contract: No number of another branch is taken

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads `CancelReason`, `UndoActor`, `Order` and `OrderShipped`
- **THEN** nothing earlier is changed or missing, and the values 9 to 12 of `CancelReason`, the value 7 of `UndoActor`, field 34 of `Order` and the fields 7 to 14 of `OrderShipped` are free or hold the names of logistics
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNumbersOfLogisticsStayFree`

#### Scenario: Return lines contract: A claim names its lines in every status

- **WHEN** the descriptor test reads the field 40 of `ReturnChanged` and `ReturnLineFact`
- **THEN** they have the names, numbers and types of the design, and a line does not carry an amount or a title
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheEventsNameTheReturnedLines`

### Requirement: An order names the stage of everything that takes it back

`order.proto` SHALL define `UndoStage` with the 16 stages of the design of change `undo-feedback-contract` and IN_DISPUTE as 20, and `OrderService.ListOrderUndos`, which answers for one order each claim, cancel and goodwill refund as an `OrderUndo` with its stage, the time that the stage names, the money and the xu that go back, the reasons as enums, whether staff paid the money by hand, whether its parts could not be calculated, while a dispute is open whether the seller reported the cash, what a ruling awarded, and the actions that the caller may take. It SHALL tell staff which dispute holds the money, since when, and whether the dispute was announced, and the seller and staff whether the money of the order waits for the ruling. `UndoStage` SHALL have no value for a state that no code can write yet. The comment of the RPC SHALL name who may call it, and the comments of `OrderUndo` which fields only the seller and staff, and only staff, get.

#### Scenario: Stage contract: The stages and the list have fixed names and numbers

- **WHEN** the descriptor test reads `UndoStage`, `UndoAction`, `OrderUndo` and the request and response of `ListOrderUndos`
- **THEN** every value and field has the name, number and type of the designs of the changes `undo-feedback-contract` and `dispute-contract`: IN_DISPUTE and CLOSE_DISPUTE_HOLD are 20, and the fields 45 to 50 of `OrderUndo` are `cash_reported`, `awarded_value`, `dispute_id`, `dispute_opened_at`, `dispute_unconfirmed` and `order_money_held`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheStagesHaveFixedNamesAndNumbers`

#### Scenario: Stage contract: No stage is ahead of the code

- **WHEN** the descriptor test looks for a stage of goods on their way back or of a debt
- **THEN** there is none, and the comment of the enum names the step that adds the first; a value without a row in the tables of the designs fails the test
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestNoStageIsAheadOfTheCode`

### Requirement: Staff read their work from queues

`OrderService.ListUndoWork` SHALL take a queue of `UndoQueue` and a page, and SHALL answer rows with the time since when each is in the queue and whether it is late, and for each queue that the caller may open the count and the oldest time. The comment SHALL name the permission of each queue; IN_DISPUTE is 20 and needs `dispute.view`. `StaffReturnRow` SHALL carry the claim as an `OrderUndo`.

#### Scenario: Stage contract: The queues have fixed names and numbers

- **WHEN** the descriptor test reads `UndoQueue`, `UndoWork`, `UndoQueueCount`, the request and response of `ListUndoWork` and field 3 of `StaffReturnRow`
- **THEN** each has the name, number and type of the designs of the changes `undo-feedback-contract` and `dispute-contract`, and the comment of the RPC does not leave out a queue
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheQueuesHaveFixedNamesAndNumbers`

### Requirement: The events of an undo carry its stage

`UndoDecided`, `ReturnChanged` and `UndoProgressed` SHALL carry the stage, the time that the stage names, whether the person who acted is the buyer or the seller of the order, and whether the account of either was erased. `UndoProgressed` SHALL also carry the stage before, a version that rises with every change of stage, the channel and the actor; `UndoDecided` and `UndoProgressed` the payment method of the order; `ReturnChanged` the stage before and, while a dispute is open, whether the money of the order waits for the ruling, and of an approval the money and the xu as the refund would be then. A dispute that opens or ends without a new status SHALL be told by `ReturnChanged` with the same status and an event id of its own, which its comment names. None of the three SHALL carry the id of the person who acted, or typed text.

#### Scenario: Stage contract: The new fields have fixed names and numbers

- **WHEN** the descriptor test reads the fields 32 to 39 of `UndoDecided`, 14 to 22, 45 and 46 of `ReturnChanged` and 11 to 21 of `UndoProgressed`
- **THEN** each has the name, number and type of the designs of the changes `undo-feedback-contract` and `dispute-contract`, and no earlier field changed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheEventsCarryTheStage`

#### Scenario: Stage contract: An event does not name who acted

- **WHEN** the descriptor test walks the string fields of the three events
- **THEN** each is an id of an undo, a return, an order, a buyer or a seller, or the currency of `UndoDecided`, and none is an actor, a note or a text
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheEventsNameNoActorAndNoText`
