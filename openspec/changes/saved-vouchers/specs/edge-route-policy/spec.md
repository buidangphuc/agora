## ADDED Requirements

### Requirement: The voucher save calls are routed for signed-in users

`gateway` SHALL route `VoucherService/SaveVoucher` and `UnsaveVoucher` for every signed-in caller without a scope and send each call once. It SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`.

#### Scenario: Saved vouchers edge: Saving needs a session and no scope
- **WHEN** a visitor and a signed-in buyer without a scope call `SaveVoucher` and `UnsaveVoucher` through the gateway
- **THEN** the visitor gets HTTP 401 and `promotion` receives no call, and each call of the buyer reaches `promotion` once with the principal of the buyer
- **VERIFIED BY**: `edge/gateway/internal/edge/voucher_save_test.go` `TestSavingAVoucherNeedsASessionAndNoScope`
