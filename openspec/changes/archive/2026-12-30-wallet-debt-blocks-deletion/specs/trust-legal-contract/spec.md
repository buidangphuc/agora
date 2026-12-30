## MODIFIED Requirements

### Requirement: Order and payment expose internal obligation RPCs

`OrderService` in `platform/order/v1/order.proto` SHALL gain `rpc GetUserObligations(GetUserObligationsRequest) returns (GetUserObligationsResponse)` with `GetUserObligationsRequest {string user_id=1}` and `GetUserObligationsResponse {int32 open_buyer_orders=1, int32 open_seller_orders=2, int32 open_returns=3}`. `PaymentService` in `platform/payment/v1/payment.proto` SHALL gain `rpc GetPayoutObligations(GetPayoutObligationsRequest) returns (GetPayoutObligationsResponse)` with `GetPayoutObligationsRequest {string user_id=1}` and `GetPayoutObligationsResponse {int64 available_balance=1, int64 held_balance=2, int32 pending_payouts=3, int64 debt_balance=4}`. Both comments SHALL state: internal, service-to-service only, SERVICE principal with scope `order.internal.read` or `payment.internal.read` respectively, USER, anonymous and admin principals get `PERMISSION_DENIED`, NOT routed at the gateway (501). The comment of `RequestPayout` SHALL state `FAILED_PRECONDITION` "seller verification required" unless the seller status is VERIFIED and `UNAVAILABLE` when verification cannot be read; no field of its request or response changes.

#### Scenario: Trust legal contract: GetUserObligations exists with fixed messages
- **WHEN** the descriptor test reads `OrderService`
- **THEN** every existing RPC is unchanged and `GetUserObligations` has request `user_id`=1 string and response fields 1 to 3 of type int32
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: GetPayoutObligations exists with fixed messages
- **WHEN** the descriptor test reads `PaymentService`
- **THEN** every existing RPC is unchanged and `GetPayoutObligations` has request `user_id`=1 string and response `available_balance`=1 int64, `held_balance`=2 int64, `pending_payouts`=3 int32, `debt_balance`=4 int64
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Obligation responses round-trip extreme values
- **WHEN** a `GetPayoutObligationsResponse` with `available_balance` 9223372036854775807 and a `GetUserObligationsResponse` with all counts zero are serialised and parsed
- **THEN** the first parses back equal and the second parses back as the empty message
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Obligation RPCs are documented as internal
- **WHEN** a reader opens the comments of both RPCs to learn who may call them
- **THEN** they contain "service principal", the scope name, "PERMISSION_DENIED" and "NOT routed at the gateway"
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Payout gate wording is documented
- **WHEN** a reader opens the comment of `RequestPayout`
- **THEN** it contains "seller verification required", "VERIFIED", "FAILED_PRECONDITION" and "UNAVAILABLE"
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Payout request fields are unchanged
- **WHEN** the descriptor test reads `RequestPayoutRequest`
- **THEN** its fields equal the committed pre-change expectations
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)

#### Scenario: Trust legal contract: Missing internal note is caught
- **WHEN** the comment helper runs against a fixture `GetUserObligations` comment lacking "NOT routed at the gateway"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: Go test `contracts/platform/identity/v1/trust_legal_compat_test.go` (tasks 2.1)
