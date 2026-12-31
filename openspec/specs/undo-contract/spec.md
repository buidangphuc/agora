# undo-contract Specification

## Purpose
Defines the event, the enums and the calls by which `order` announces an undo and the parties decide a return and settle its cash.

## Requirements

### Requirement: One event carries every decided undo

`order.proto` SHALL define `UndoDecided` with the id, the order, both parties, the kind, the actor, the channel, the reason code, the value and its parts, the sums undone so far, the value and the goods value of the order, the lines of the order and the paid time. Every fixed set in it SHALL be an enum. It SHALL carry no typed text and no contact data.

#### Scenario: Undo contract: The event has fixed names and numbers

- **WHEN** the descriptor test reads `UndoDecided`, `UndoKind`, `UndoActor`, `UndoChannel` and `UndoMoneyState`
- **THEN** every field and value has the name, number and type of the design of change `undo-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedHasFixedNamesAndNumbers`

#### Scenario: Undo contract: The event does not carry typed text

- **WHEN** the descriptor test looks for a field for a note, an address or a phone number in `UndoDecided`
- **THEN** there is none, and the reasons are of type `CancelReason` and `ReturnReason`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedCarriesNoTypedText`

#### Scenario: Undo contract: No earlier number changes

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads the values 0 to 5 of `ReturnStatus` and the fields 1 to 16 of `OrderReturn`
- **THEN** no name, number or type is changed or missing, and `RETURN_STATUS_REFUND_DECIDED` is 6
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestTheUndoContractChangesNoEarlierNumber`

### Requirement: A return is decided and its cash is followed by name

`OrderService` SHALL define `DecideReturn` with the decisions approve, reject and refund now, and `ReportCashPaid`, `ConfirmCashReceived` and `CloseCashClaim`, each named by the return. `OrderReturn` SHALL carry `money_state`. No request of these RPCs SHALL carry an amount or a target status.

#### Scenario: Undo contract: A decision cannot name an amount

- **WHEN** the descriptor test reads the requests of the four RPCs
- **THEN** they hold a return id, a `ReturnDecision` and, for `CloseCashClaim`, a note, and no integer field and no `ReturnStatus`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestADecisionNamesNoAmount`

### Requirement: Every return status and cash state has a text

The web contract SHALL give a Vietnamese text to every `ReturnStatus`, and to every cash state one text for each of the three apps. A decided return SHALL read "Đã chấp nhận hoàn tiền" and not "Đã hoàn tiền".

#### Scenario: Undo contract: A value of the contract does not read as unknown

- **WHEN** the test walks every value of `ReturnStatus`, and the five cash states in the tables of the three apps
- **THEN** each has its own text, `REFUND_DECIDED` reads "Đã chấp nhận hoàn tiền", and only a number that is not in the contract reads "Chưa xác định"
- **VERIFIED BY**: `packages/web/contract/src/views/enum-coverage.test.ts` `has its own text for every value of the contract`, `packages/web/contract/src/views/orders.test.ts` `names every cash state for buyer, seller and staff`
