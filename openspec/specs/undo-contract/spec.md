# undo-contract Specification

## Purpose
Defines the event, the enums and the calls by which `order` announces an undo and the parties decide a return and settle its cash.

## Requirements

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

### Requirement: A return is decided and its cash is followed by name

`OrderService` SHALL define `DecideReturn` with the decisions approve, reject and refund now, and `ReportCashPaid`, `ConfirmCashReceived` and `CloseCashClaim`, each named by the return. No request of these RPCs SHALL carry an amount or a target status. A rejection names its reason by a code.

#### Scenario: Undo contract: A decision cannot name an amount

- **WHEN** the descriptor test reads the requests of the four RPCs
- **THEN** they hold a return id, a `ReturnDecision` with a `ReturnRejectReason` and, for `CloseCashClaim`, a note, and no integer field and no `ReturnStatus`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestADecisionNamesNoAmount`

### Requirement: A goodwill refund is asked for by its parts

`OrderService` SHALL define `CreateGoodwillRefund` with the order, a refund id chosen by the caller, an amount for goods, one for shipping, a note and who bears it. Its response SHALL name the undo, its money, its xu, its channel and the return id of a claim, and SHALL hold no order and no contact data. The comment of the RPC SHALL name who may call it, what a repeat does who may name AGORA, and the three reasons of a refusal.

#### Scenario: One decider contract: The request and the response have fixed names and numbers

- **WHEN** the descriptor test reads `CreateGoodwillRefundRequest`, `CreateGoodwillRefundResponse` and `UndoBearer`
- **THEN** every field and value has the name, number and type of the design of change `one-decider-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheGoodwillRefundHasFixedNamesAndNumbers`

#### Scenario: One decider contract: The answer does not hold the order

- **WHEN** the descriptor test walks every message that `CreateGoodwillRefundResponse` can reach
- **THEN** none is `Order` or `Address`, and there is no field for a note
- **VERIFIED BY**: `contracts/platform/order/v1/goodwill_contract_test.go` `TestTheGoodwillAnswerHoldsNoOrder`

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

### Requirement: Payment answers an undo in one event

`payment.proto` SHALL define `UndoMoneyChanged` with the undo, the order, a version, the booking state, the code of a refusal, the state of the transfer, the commission that went back, what the seller's wallet got or gave, the money that came late, whether the cash of the undo is known to be done, and the time. The three sets SHALL be the enums `UndoBookingState`, `UndoRefusal` and `UndoTransferState`. The event SHALL carry no buyer, no seller and no typed text. `UndoMoneyState` SHALL have a value for each state of a transfer.

#### Scenario: Answer contract: The answer has fixed names and numbers

- **WHEN** the descriptor test reads `UndoMoneyChanged`, `UndoBookingState`, `UndoTransferState`, `UndoRefusal` and the values 9 to 12 of `UndoMoneyState`
- **THEN** every field and value has the name, number and type of the design of change `payment-answers-contract`
- **VERIFIED BY**: `contracts/platform/payment/v1/undo_money_contract_test.go` `TestTheAnswerHasFixedNamesAndNumbers`, `contracts/platform/order/v1/undo_answer_contract_test.go` `TestTheMoneyStatesOfATransferHaveFixedNumbers`

#### Scenario: Answer contract: The answer names nobody

- **WHEN** the descriptor test looks for a buyer, a seller, a note, a message or an address in `UndoMoneyChanged`
- **THEN** the event does not carry any of them, and its only strings are the two ids
- **VERIFIED BY**: `contracts/platform/payment/v1/undo_money_contract_test.go` `TestTheAnswerNamesNobody`

#### Scenario: Answer contract: A refund paid by hand names its transfer

- **WHEN** the descriptor test reads `ProviderRefund`, `ResolveProviderRefundRequest`, `GetOrderSettlementResponse` and `WalletTransactionType`
- **THEN** `bank_reference` is field 13 and field 4, `compensation` is field 11, COMPENSATION is 12, and nothing earlier has changed
- **VERIFIED BY**: `contracts/platform/payment/v1/undo_money_contract_test.go` `TestTheFieldsOfTheNewBooksHaveFixedNumbers`

#### Scenario: Answer contract: The answers match what order reads

- **WHEN** the producer test builds a booked, a refused, a cash and a late answer
- **THEN** each equals its golden file, which the consumer test of `order` reads
- **VERIFIED BY**: `contexts/payment/payment/internal/events/undo_money_test.go` `TestTheAnswersMatchTheGoldenFiles`

### Requirement: What order decides is kept for the tests of payment

The repository SHALL hold a file of random orders with the undos that `order` decides for them, written by the calculation and the event builder of `order`. A test of `order` SHALL fail when the file is not what they give. The file SHALL hold orders of each kind that has a rule of its own: vouchers that pay all goods or everything, xu only, cash with and without xu and voucher, an unpaid cancel, a claim that was cut, a cancel after the order was fully undone with a refund that Agora bears, all goods returned without the shipping fee, the same after a goodwill refund that Agora bears, the last return with the shipping fee, a return of value 0, and all goods refunded without coming back. Its returns of goods SHALL carry their lines.

#### Scenario: Answer contract: The series are what order decides

- **WHEN** the producer test plans the random orders again from their seed and builds the events
- **THEN** they equal `contracts/testdata/undo-series.json`, and each kind of order has at least 5 series
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_series_test.go` `TestTheSeriesAreWhatOrderDecides`

#### Scenario: Answer contract: A file that order did not write is refused

- **WHEN** one amount of a series is changed by hand, or a kind of order has fewer than 5 series
- **THEN** the check of the file fails and names the series or the kind
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_series_test.go` `TestASeriesThatOrderDidNotDecideIsRefused`

### Requirement: An undo is asked about again with the same body

`order.proto` SHALL define `UndoMoneyRepeated` with the whole `UndoDecided`, the number of the ask and the present state of the money, and `OrderService.RetryUndoBooking`, which names an undo and nothing else and answers its booking state. The comment of the RPC SHALL name who may call it, what it does with a refused undo and with every other one, and that it books nothing itself.

#### Scenario: Answer contract: The question holds the first event

- **WHEN** the descriptor test reads `UndoMoneyRepeated`, `RetryUndoBookingRequest` and `RetryUndoBookingResponse`
- **THEN** field 1 of the first is of the type `UndoDecided`, the request has one field and does not carry an amount or a state, and the names and numbers are those of the design
- **VERIFIED BY**: `contracts/platform/order/v1/undo_answer_contract_test.go` `TestTheQuestionHoldsTheFirstEvent`

#### Scenario: Answer contract: No number of another branch is taken

- **WHEN** the descriptor test reads `UndoActor` and `ReturnStatus`
- **THEN** the value 7 of each is free or holds the name of logistics, DELIVERY and CLOSED
- **VERIFIED BY**: `contracts/platform/order/v1/undo_answer_contract_test.go` `TestTheNumbersOfTheDeliveryCancelStayFree`

### Requirement: The money of an order names every undo

`OrderMoney` SHALL list every undo of an order as `UndoMoney`, cancels and undos without money included, with its parts, its bearer, its channel, its booking state, the version of the last answer and the state of its money, and SHALL carry the time of the release of the order. `GetUserObligationsResponse` SHALL count the open refunds of a user. Neither SHALL carry a buyer.

#### Scenario: Answer contract: Every undo is listed with its parts

- **WHEN** the descriptor test reads `UndoMoney`, the fields 13 and 14 of `OrderMoney` and field 4 of `GetUserObligationsResponse`
- **THEN** each has the name, number and type of the design, and the three do not carry a buyer
- **VERIFIED BY**: `contracts/platform/order/v1/undo_answer_contract_test.go` `TestTheMoneyOfAnOrderNamesEveryUndo`

### Requirement: The readers of an undo are tested on what order sends

The tests of `order` SHALL keep one golden file of `UndoDecided` per kind and channel that it writes, and those of `payment` one of `UndoMoneyChanged` per kind of answer, so that a reader is tested on what the other side really sends. The fields and messages that listed refunded and valued returns apart SHALL be gone from `OrderMoney`, their numbers and names reserved.

#### Scenario: One decider contract: The golden undos match what the order writes

- **WHEN** the producer test builds the undo of a paid cancel, an unpaid cancel, a return paid online and a cash return
- **THEN** each equals its golden file, and a field that is missing or changed fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/events/undo_contract_test.go` `TestTheUndosMatchTheGoldenFilesThatReadersUse`

#### Scenario: Old books: The older lists are gone

- **WHEN** the descriptor test reads `OrderMoney` and `PaymentRefundSource`, and the test looks for the removed names in the apps, the services, the gateway and the e2e suite
- **THEN** `refunded_returns`, `valued_returns`, `RefundedReturn`, `ValuedReturn` and the source LEGACY are gone, the numbers 10, 12 and 4 are reserved, and no code names them
- **VERIFIED BY**: `contracts/platform/order/v1/old_books_contract_test.go` `TestTheOlderListsAreGone`

#### Scenario: Old books: The older tables are gone

- **WHEN** every migration of `payment` runs on an empty database and on one with rows in the older tables
- **THEN** `payment_refunds`, `cod_share_reversals`, `wallet_ledger`, `seller_wallets`, `wallet_transactions` and `payout_requests.ledger_entry_id` do not exist, and the open items of the rules that went are closed
- **VERIFIED BY**: `contexts/payment/payment/internal/store/schema_pg_test.go` `TestTheOlderBooksAreGone`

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

### Requirement: Staff read their work from queues

`OrderService.ListUndoWork` SHALL take a queue of `UndoQueue` and a page, and SHALL answer rows with the time since when each is in the queue and whether it is late, and for each queue that the caller may open the count and the oldest time. The comment SHALL name the permission of each queue; IN_DISPUTE is 20 and needs `dispute.view`. `StaffReturnRow` SHALL carry the claim as an `OrderUndo`.

#### Scenario: Stage contract: The queues have fixed names and numbers

- **WHEN** the descriptor test reads `UndoQueue`, `UndoWork`, `UndoQueueCount`, the request and response of `ListUndoWork` and field 3 of `StaffReturnRow`
- **THEN** each has the name, number and type of the designs of the changes `undo-feedback-contract` and `dispute-contract`, and the comment of the RPC does not leave out a queue
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestTheQueuesHaveFixedNamesAndNumbers`

### Requirement: A rejection names its reason by a code

`ReturnRejectReason` SHALL hold the reasons for which a return is refused. `DecideReturnRequest.reject_reason` SHALL carry it, with the comment that it is required for REJECT and refused for every other decision. `ReturnChanged` and `OrderUndo` SHALL carry it too. There SHALL be no field for typed text about a rejection.

#### Scenario: Stage contract: The reason of a rejection is an enum everywhere

- **WHEN** the descriptor test reads the enum, field 3 of `DecideReturnRequest`, field 18 of `ReturnChanged` and field 18 of `OrderUndo`
- **THEN** all three fields have the type `ReturnRejectReason`, and none of the three messages has a field for a rejection in words, which is not allowed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestARejectionNamesItsReasonByACode`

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

### Requirement: An undo says whether it closes the goods

`UndoDecided.closes_goods` SHALL be true for the undo after which no goods of the order count as sold, when they still did before it, and false for every other. Its comment SHALL say that at most one undo of an order has it, and that `all_goods_undone` does not tell this.

#### Scenario: Stage contract: The flag for the goods is a field of its own

- **WHEN** the descriptor test reads field 39 of `UndoDecided` and the comments of the fields 26 and 39
- **THEN** it is a bool with the name `closes_goods`, its comment says "at most one undo of an order", and field 26 is not changed
- **VERIFIED BY**: `contracts/platform/order/v1/undo_stage_contract_test.go` `TestAnUndoSaysWhetherItClosesTheGoods`

### Requirement: One contract tells the state of a refund

`ListOrderReturns` and the parts, deadlines and cash states of `OrderReturn` and `StaffReturnRow` SHALL be gone, their numbers and names reserved, and no reader of the contract SHALL use them. A column or another message MAY have the same name. `OrderReturn` SHALL NOT say whether a return can be disputed; its number 10 and the name `can_escalate` SHALL be reserved. `allowed_actions` of `ListOrderUndos` tells it to the buyer, and `OpenDisputeHold` decides it.

#### Scenario: Older feedback: Nothing names what went

- **WHEN** the test reads the descriptors and searches the apps, the services, the gateway, the seed and the e2e suite for the removed call and for the accessors and JSON names that no other message has
- **THEN** the call and the fields do not exist, their numbers are reserved, and a file that still names one fails the test
- **VERIFIED BY**: `contracts/platform/order/v1/older_feedback_contract_test.go` `TestTheOlderFeedbackIsGone`

#### Scenario: Older feedback: A dispute can still be checked

- **WHEN** the buyer of a rejected return inside and outside the time for a dispute reads `ListOrderUndos` and then calls `CreateDispute`
- **THEN** DISPUTE is offered and the dispute is stored in the first case, and it is not offered and refused with DISPUTE_NOT_ALLOWED in the second
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestAnActionIsOfferedExactlyWhenItIsAccepted`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`

### Requirement: Every return status has a word for the filter of staff

The web contract SHALL give every `ReturnStatus` its own Vietnamese word for the tabs by which staff filter returns. A number that is not in the contract SHALL read "Không xác định". No page SHALL use these words for the state of a refund; that is the stage (`undo-words`).

#### Scenario: Older feedback: A status does not read as unknown

- **WHEN** the test walks every value of `ReturnStatus` and a number that is not in the contract
- **THEN** each value has its own word, and only the number reads "Không xác định"
- **VERIFIED BY**: `packages/web/contract/src/views/enum-coverage.test.ts` `has its own text for every value of the contract`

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
- **THEN** nothing earlier is changed or missing, the stages 17 to 19 do not exist, and none of these fields is taken
- **VERIFIED BY**: `contracts/platform/order/v1/return_lines_contract_test.go` `TestTheNumbersOfTheNextStepsStayFree`

### Requirement: The events of a claim are kept for their readers

The tests of `order` SHALL keep one golden file of `ReturnChanged` for a new and for an approved return of goods, and the golden files of a decided return SHALL carry its lines, so that `notification` is tested on what `order` really sends.

#### Scenario: Return lines: A claim matches its golden file

- **WHEN** the producer test builds `ReturnChanged` of a new and of an approved return of two lines, and `UndoDecided` of the decided one, online and in cash
- **THEN** each equals its golden file, and a field that is missing or changed fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestTheClaimsMatchTheGoldenFiles`

#### Scenario: Return lines: A closed claim names its lines too

- **WHEN** an order with an open return of goods, on data from before its delivery was known, is cancelled
- **THEN** the `ReturnChanged` of the status CLOSED has the lines of the claim, and the `UndoDecided` of the cancel has none
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestAClosedClaimNamesItsLines`
