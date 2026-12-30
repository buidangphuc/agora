## MODIFIED Requirements

### Requirement: Seller fee charge RPC
`PaymentService` SHALL add `rpc ChargeSellerFee(ChargeSellerFeeRequest) returns (ChargeSellerFeeResponse)` with `enum SellerFeeKind { SELLER_FEE_KIND_UNSPECIFIED = 0; SELLER_FEE_KIND_SUBSCRIPTION = 1; SELLER_FEE_KIND_AD_SPEND = 2; }`, `ChargeSellerFeeRequest { string seller_id = 1; int64 amount = 2; SellerFeeKind kind = 3; string reference_id = 4; }` and `ChargeSellerFeeResponse { string entry_id = 1; bool created = 2; }`. The comments SHALL state that the RPC is service-to-service only and not exposed by `gateway`, that `amount` is integer VND greater than 0 and any other value is INVALID_ARGUMENT, that `reference_id` is the idempotency key and a replay returns `created = false` with nothing booked, that a fee may use money on hold and FAILED_PRECONDITION is returned with nothing booked when the amount would exceed the balance, and that `SELLER_FEE_KIND_AD_SPEND` is reserved and rejected in v1.

#### Scenario: RPC, enum and messages present at the specified numbers
- **WHEN** the descriptors of `PaymentService`, `SellerFeeKind`, `ChargeSellerFeeRequest` and `ChargeSellerFeeResponse` are inspected
- **THEN** the method exists from request to response type, the enum has values 0 to 2 with the names above, the request has fields 1 to 4 and the response has `entry_id=1 string` and `created=2 bool`
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_ChargeSellerFeeShape"

#### Scenario: Idempotency and error rules are documented
- **WHEN** the comments on the `ChargeSellerFee` rpc, `amount`, `reference_id` and `created` are read
- **THEN** they state that `amount` must be greater than 0 else INVALID_ARGUMENT, that a replayed `reference_id` returns `created` false with nothing booked, that a fee may use money on hold, and that FAILED_PRECONDITION means nothing was booked
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_ChargeSellerFeeSemanticsDocumented"

#### Scenario: The RPC is documented as internal and ad spend as reserved
- **WHEN** the comments on the `ChargeSellerFee` rpc and on `SELLER_FEE_KIND_AD_SPEND` are read
- **THEN** the first states that the RPC is service-to-service only and not exposed by `gateway`, and the second that the value is reserved and rejected in v1
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_ChargeSellerFeeInternalOnlyDocumented"

#### Scenario: Fee charge is not reachable by a seller through the edge
- **WHEN** the comment on the `ChargeSellerFee` rpc is read for permission
- **THEN** it states that no end-user principal or scope may call it, so a seller cannot debit another seller's wallet
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_ChargeSellerFeeNoUserScopeDocumented"

#### Scenario: Existing payment surface is untouched
- **WHEN** the `PaymentService` methods and the messages that existed before this change are compared with the baseline pinned in the test
- **THEN** every earlier rpc, message, field name, number and type is identical, including `WalletEntry.type` as a string
- **VERIFIED BY**: `contracts/platform/payment/v1/monetization_compat_test.go` "TestMonetization_ExistingPaymentSurfaceUntouched"
