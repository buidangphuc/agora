## MODIFIED Requirements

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

- **WHEN** the descriptor test reads `ProviderRefund`, `ResolveProviderRefundRequest` and `WalletTransactionType`
- **THEN** `bank_reference` is field 13 and field 4, COMPENSATION is 12, and nothing earlier has changed
- **VERIFIED BY**: `contracts/platform/payment/v1/undo_money_contract_test.go` `TestTheFieldsOfTheNewBooksHaveFixedNumbers`

#### Scenario: Answer contract: The answers match what order reads

- **WHEN** the producer test builds a booked, a refused, a cash and a late answer
- **THEN** each equals its golden file, which the consumer test of `order` reads
- **VERIFIED BY**: `contexts/payment/payment/internal/events/undo_money_test.go` `TestTheAnswersMatchTheGoldenFiles`
