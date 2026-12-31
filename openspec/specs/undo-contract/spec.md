# undo-contract Specification

## Purpose
Defines the event, the enums and the calls by which `order` announces an undo and the parties decide a return and settle its cash.

## Requirements

### Requirement: One event carries every decided undo

`order.proto` SHALL define `UndoDecided` with the id, the order, both parties, the kind (cancel, return or goodwill), the actor, the channel, who bears it, the reason code, the value and its parts, the sums undone so far, the value and the goods value of the order, the lines of the order and the paid time. Every fixed set in it SHALL be an enum. It SHALL carry no typed text and no contact data.

#### Scenario: Undo contract: The event has fixed names and numbers

- **WHEN** the descriptor test reads `UndoDecided`, `UndoKind`, `UndoActor`, `UndoChannel` and `UndoMoneyState`
- **THEN** every field and value has the name, number and type of the designs of the changes `undo-contract` and `one-decider-contract`: GOODWILL is 3 and `borne_by` is 30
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

### Requirement: A goodwill refund is asked for by its parts

`OrderService` SHALL define `CreateGoodwillRefund` with the order, a refund id chosen by the caller, an amount for goods, one for shipping, a note and who bears it. Its response SHALL name the undo, its money, its xu, its channel and the return id of a claim, and SHALL hold no order and no contact data. The comment of the RPC SHALL name who may call it, what a repeat does and the four reasons of a refusal.

#### Scenario: One decider contract: The request and the response have fixed names and numbers

- **WHEN** the descriptor test reads `CreateGoodwillRefundRequest`, `CreateGoodwillRefundResponse` and `UndoBearer`
- **THEN** every field and value has the name, number and type of the design of change `one-decider-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheGoodwillRefundHasFixedNamesAndNumbers`

#### Scenario: One decider contract: The answer does not hold the order

- **WHEN** the descriptor test walks every message that `CreateGoodwillRefundResponse` can reach
- **THEN** none is `Order` or `Address`, and there is no field for a note
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheGoodwillAnswerHoldsNoOrder`

### Requirement: A claim and its cash travel in two events

`order.proto` SHALL define `ReturnChanged` with the ids, the new and the previous status, the kind, the actor, the reason code and the amounts of a return, and `UndoProgressed` with the ids, the new and the previous cash state, the money and the xu of an undo. Neither SHALL carry typed text. `OrderReturnsClosed` SHALL say whether all goods of the order were undone. `OrderReturn` SHALL carry its kind, and `RefundedReturn` the id of its undo.

#### Scenario: One decider contract: The new events have fixed names and numbers

- **WHEN** the descriptor test reads `ReturnChanged`, `UndoProgressed`, `ReturnKind`, field 4 of `OrderReturnsClosed`, field 18 of `OrderReturn` and field 3 of `RefundedReturn`
- **THEN** each has the name, number and type of the design of change `one-decider-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheClaimEventsHaveFixedNamesAndNumbers`

#### Scenario: One decider contract: The new events do not carry typed text

- **WHEN** the descriptor test looks for a field for a note, a reason in words, an address or a phone number in both events
- **THEN** there is none, and every set of values is an enum
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNewEventsCarryNoTypedText`

#### Scenario: One decider contract: No number of another branch is taken

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads `CancelReason`, `UndoActor`, `Order` and `OrderShipped`
- **THEN** nothing earlier is changed or missing, and the values 9 to 12 of `CancelReason`, the value 7 of `UndoActor`, field 34 of `Order` and the fields 7 to 14 of `OrderShipped` are free or hold the names of logistics
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheNumbersOfLogisticsStayFree`

### Requirement: The readers of an undo have something to check against

`order` SHALL name the undo of every refunded return in `ListOrderMoney`, and its tests SHALL keep one golden file of `UndoDecided` per kind and channel that it writes, so that a reader is tested on what `order` really sends.

#### Scenario: One decider contract: A refunded return names its undo

- **WHEN** `ListOrderMoney` lists an online order with two decided returns
- **THEN** each refunded return carries its return id and the undo id `return:<return_id>`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestARefundedReturnNamesItsUndo`, `contexts/ordering/order/internal/rpc/order_money_test.go` `TestARefundedReturnNamesItsUndoOnTheWire`

#### Scenario: One decider contract: The golden undos match what the order writes

- **WHEN** the producer test builds the undo of a paid cancel, an unpaid cancel, a return paid online and a cash return
- **THEN** each equals its golden file, and a field that is missing or changed fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_contract_test.go` `TestTheUndosMatchTheGoldenFilesThatReadersUse`

### Requirement: Every kind of return has a word

The web contract SHALL give a Vietnamese word to every `ReturnKind`: "Trả hàng" for goods and "Hoàn tiền thiện chí" for a refund without goods. A return without a kind SHALL read as one of goods. A kind that the build does not know SHALL read as "Chưa xác định".

#### Scenario: One decider contract: A kind does not read as unknown

- **WHEN** the test walks every value of `ReturnKind` and maps a return of each
- **THEN** each value but UNSPECIFIED has its own word, and a return without a kind reads "Trả hàng"
- **AND** a kind that the build does not know reads "Chưa xác định"
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `names every kind of return`
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `reads a kind that this build does not know as unknown`
