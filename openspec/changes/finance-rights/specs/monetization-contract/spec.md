## MODIFIED Requirements

### Requirement: Order settlement lookup RPC
`PaymentService` SHALL add `rpc GetOrderSettlement(GetOrderSettlementRequest) returns (GetOrderSettlementResponse)` with `GetOrderSettlementRequest { string order_id = 1; }` and `GetOrderSettlementResponse { string order_id = 1; int64 credited = 2; int64 commission = 3; int64 commission_reversed = 4; int64 refund_deducted = 5; int64 net = 6; int32 commission_rate_bps = 7; }`. The comments SHALL state that all amounts are positive integer VND, that `net = credited - commission + commission_reversed - refund_deducted`, that the caller must be the order's seller or a user with `wallet.view`, and that NOT_FOUND is returned to anyone else and for an unsettled order.

#### Scenario: RPC and messages present at the specified numbers
- **WHEN** the descriptors of `PaymentService`, `GetOrderSettlementRequest` and `GetOrderSettlementResponse` are inspected
- **THEN** the service has the `GetOrderSettlement` method from request to response type, the request has `order_id=1 string`, and the response has fields 1 to 7 with the names and types listed above
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_GetOrderSettlementShape"

#### Scenario: Net formula and access rule are documented
- **WHEN** the comments on the `GetOrderSettlement` rpc and on `net` are read
- **THEN** they contain the formula `credited - commission + commission_reversed - refund_deducted`, state access for the seller and `wallet.view`, and state NOT_FOUND for another seller's order and for an unsettled order
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_SettlementSemanticsDocumented"

#### Scenario: Another seller and an unsettled order are denied as not found
- **WHEN** the comment on the `GetOrderSettlement` rpc is read for the caller who is not the order's seller and holds no `wallet.view` and for an order with no settlement
- **THEN** it states that the permission rule returns NOT_FOUND in both cases, so the RPC does not reveal whether another seller's order exists
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_SettlementNotFoundDocumented"

#### Scenario: Amount fields are integer VND
- **WHEN** the response fields `credited`, `commission`, `commission_reversed`, `refund_deducted` and `net` are listed
- **THEN** every one has kind int64, and no float or double field exists in the two messages
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_NoFloatMoney"
