## MODIFIED Requirements

### Requirement: One event carries every decided undo

`order.proto` SHALL define `UndoDecided` with the id, the order, both parties, the kind (cancel, return or goodwill), the actor, the channel, who bears it, the reason code, the value and its parts, the sums undone so far, the value and the goods value of the order, the part of the platform voucher that paid goods, the lines of the order and the paid time. For a return it SHALL also name the kind of the claim and, when goods came back, each returned line with its units, its part of the goods value and whether its units count as undone. Every fixed set in it SHALL be an enum. `UndoActor` SHALL name DELIVERY as 7 for an order that ended because its parcel did not arrive, and `ReturnStatus` SHALL name `RETURN_STATUS_CLOSED` as 7 for a claim that was closed by that cancel and refunds nothing. It SHALL carry no typed text, no title of a product and no contact data, also not inside a line.

#### Scenario: Undo contract: The event has fixed names and numbers

- **WHEN** the descriptor test reads `UndoDecided`, `UndoKind`, `UndoActor`, `UndoChannel` and `UndoMoneyState`
- **THEN** every field and value has the name, number and type of the designs of the changes `undo-contract` and `one-decider-contract`: GOODWILL is 3, DELIVERY is 7 and `borne_by` is 30; `platform_voucher_goods` is 31 as in the design of `payment-answers-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedHasFixedNamesAndNumbers`

#### Scenario: Undo contract: The event does not carry typed text

- **WHEN** the descriptor test looks for a field for a note, an address or a phone number in `UndoDecided`
- **THEN** there is none, and the reasons are of type `CancelReason` and `ReturnReason`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedCarriesNoTypedText`

#### Scenario: Undo contract: No earlier number changes

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads the values 0 to 5 of `ReturnStatus` and the fields 1 to 16 of `OrderReturn`
- **THEN** no name, number or type is changed or missing, `RETURN_STATUS_REFUND_DECIDED` is 6 and `RETURN_STATUS_CLOSED` is 7
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestTheUndoContractChangesNoEarlierNumber`

#### Scenario: Return lines contract: The event names the returned lines

- **WHEN** the descriptor test reads the fields 41 and 42 of `UndoDecided` and `UndoLineFact`
- **THEN** they have the names, numbers and types of the design of change `return-lines-contract`, the field 40 is still `cash_sale_at`, and the only strings of a line are ids
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheEventsNameTheReturnedLines`

### Requirement: A claim and its cash travel in two events

`order.proto` SHALL define `ReturnChanged` with the ids, the new and the previous status, the kind, the actor, the reason code, the amounts and the returned lines with their units of a return, and `UndoProgressed` with the ids, the new and the previous state of the money, the money that goes back and the xu of an undo. Neither SHALL carry typed text or the title of a product. `OrderReturnsClosed` SHALL say whether all goods of the order were undone. `OrderReturn` SHALL carry its kind.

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

#### Scenario: Return lines contract: A claim names its lines in every status

- **WHEN** the descriptor test reads the field 40 of `ReturnChanged` and `ReturnLineFact`
- **THEN** they have the names, numbers and types of the design, and a line does not carry an amount or a title
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheEventsNameTheReturnedLines`

### Requirement: A refund can be quoted before it is asked for

`OrderService.QuoteUndo` SHALL take an order and exactly one of a new return, a claim, a goodwill refund and a cancel, and SHALL answer the parts of that refund, its channel and what is left of goods and shipping. A new return SHALL be named by the same kind, reason, lines and amount as in `CreateReturnRequest`, and the answer SHALL give for every line of the order the units that can still be returned, for a claim without goods the highest amount, and whether a claim without goods blocks a return of goods. The comment SHALL say that it writes and holds nothing, that the decision can differ, and which reasons it fails with.

#### Scenario: Stage contract: The quote has fixed names and numbers

- **WHEN** the descriptor test reads `QuoteUndoRequest`, its four cases and `QuoteUndoResponse`
- **THEN** they have the names, numbers and types of the design, and the request does not name a buyer, a seller or a bearer
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheQuoteHasFixedNamesAndNumbers`

#### Scenario: Return lines contract: The quote and the request are the same claim

- **WHEN** the descriptor test compares `QuoteNewReturn` with `CreateReturnRequestRequest`
- **THEN** kind, reason, lines and amount have the same types in both, and a field of a claim that only one of them has, other than the order, the note and the request key, is not allowed
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheQuoteAndTheRequestAreTheSameClaim`

## ADDED Requirements

### Requirement: A claim names its goods

`CreateReturnRequestRequest` SHALL carry a `ReturnKind`, the lines of the order with their units, an amount, a reason code and a request key. Its comments SHALL say that GOODS names lines and no amount, that REFUND_ONLY names an amount of goods without the shipping fee and no lines, that GOODS is refused while a claim without goods stands, which fields are required, what a repeat with the same key does, and every reason of a refusal. `contracts/testdata/return-asks.json` SHALL hold the pairs of a kind and a reason that are accepted.

#### Scenario: Return lines contract: The request has fixed names and numbers

- **WHEN** the descriptor test reads `CreateReturnRequestRequest`, `OrderItemUnits`, `QuoteNewReturn`, `QuoteLine` and the fields 10 to 12 of `QuoteUndoResponse`
- **THEN** each field has the name, number and type of the design, and no earlier field is changed or missing
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestAClaimNamesItsGoods`

#### Scenario: Return lines contract: A pair that is not in the table is refused by the check

- **WHEN** the test reads `return-asks.json` and looks for GOODS with NOT_RECEIVED, REFUND_ONLY with CHANGED_MIND, a pair with an unknown name and a pair that stands twice
- **THEN** the file has the ten pairs of the design, and each of the four is not there
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheAsksAreThoseOfTheDesign`

### Requirement: Goods that came back are reported by line

`OrderService.RecordGoodsBack` SHALL take a return and the units of each of its lines that can be sold again, and SHALL answer an `UndoStockState`. `OrderUndo` SHALL carry the kind of the claim, its lines, that state and the part that is the shipping fee. The comment of the RPC SHALL say who may call it, how often, and with which reasons it fails; the comments of `OrderUndo` and `UndoLine` SHALL name the fields that not every reader gets. `ListingService.ReturnStock` SHALL take a key and the units of each reservation, and its comment SHALL say that only a service may call it and when it is refused.

#### Scenario: Return lines contract: The stock has fixed names and numbers

- **WHEN** the descriptor test reads `UndoStockState`, the value 11 of `UndoAction`, `RecordGoodsBack`, `ReturnStock`, their messages, `UndoLine`, the fields 40 to 43 of `OrderUndo` and the field 4 of `ReservationState`
- **THEN** each has the name, number and type of the design
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheStockOfAReturnHasFixedNames`, `contracts/platform/listing/v1/return_stock_contract_test.go` `TestReturnStockHasFixedNames`

#### Scenario: Return lines contract: No number of another branch is taken

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads `UndoStage`, `UndoQueue`, the fields from 43 on of `UndoDecided` and `ReturnChanged`, and the field 44 of `OrderUndo`
- **THEN** nothing earlier is changed or missing, the stages 17 to 19 do not exist, and none of these fields is taken except the fields 45 and 46 of `ReturnChanged`, which hold the names of disputes
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheNumbersOfTheNextStepsStayFree`
