## MODIFIED Requirements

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
