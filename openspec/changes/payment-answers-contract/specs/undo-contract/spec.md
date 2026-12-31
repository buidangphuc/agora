## ADDED Requirements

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

The repository SHALL hold a file of random orders with the undos that `order` decides for them, written by the calculation and the event builder of `order`. A test of `order` SHALL fail when the file is not what they give. The file SHALL hold orders of each kind that has a rule of its own: vouchers that pay all goods or everything, xu only, cash with and without xu and voucher, an unpaid cancel, a claim that was cut, and a cancel after the order was fully undone with a refund that Agora bears.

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

## MODIFIED Requirements

### Requirement: One event carries every decided undo

`order.proto` SHALL define `UndoDecided` with the id, the order, both parties, the kind (cancel, return or goodwill), the actor, the channel, who bears it, the reason code, the value and its parts, the sums undone so far, the value and the goods value of the order, the part of the platform voucher that paid goods, the lines of the order and the paid time. Every fixed set in it SHALL be an enum. It SHALL carry no typed text and no contact data.

#### Scenario: Undo contract: The event has fixed names and numbers

- **WHEN** the descriptor test reads `UndoDecided`, `UndoKind`, `UndoActor`, `UndoChannel` and `UndoMoneyState`
- **THEN** every field and value has the name, number and type of the designs of the changes `undo-contract` and `one-decider-contract`: GOODWILL is 3 and `borne_by` is 30; `platform_voucher_goods` is 31 as in the design of `payment-answers-contract`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedHasFixedNamesAndNumbers`

#### Scenario: Undo contract: The event does not carry typed text

- **WHEN** the descriptor test looks for a field for a note, an address or a phone number in `UndoDecided`
- **THEN** there is none, and the reasons are of type `CancelReason` and `ReturnReason`
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestUndoDecidedCarriesNoTypedText`

#### Scenario: Undo contract: No earlier number changes

- **WHEN** `buf breaking` compares the contract with `main`, and the descriptor test reads the values 0 to 5 of `ReturnStatus` and the fields 1 to 16 of `OrderReturn`
- **THEN** no name, number or type is changed or missing, and `RETURN_STATUS_REFUND_DECIDED` is 6
- **VERIFIED BY**: `contracts/platform/order/v1/undo_contract_test.go` `TestTheUndoContractChangesNoEarlierNumber`
