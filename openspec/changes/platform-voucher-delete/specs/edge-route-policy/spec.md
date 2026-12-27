## ADDED Requirements

### Requirement: DeleteVoucher is gated on voucher.edit at the edge

`gateway` SHALL require `voucher.edit` on `VoucherService/DeleteVoucher` before forwarding and send the call once. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the scope `permission_denied` (HTTP 403), and `promotion` SHALL receive no call.

#### Scenario: Voucher delete edge: The call needs voucher.edit
- **WHEN** a visitor, a token with `admin` only and a token with `voucher.edit` call `DeleteVoucher` through the gateway
- **THEN** the answers are HTTP 401, 403 and 200, and `promotion` receives one call
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestPromotionProceduresNeedTheirStaffPermission`, `TestOldAdminScopesOpenNoPromotionProcedure`, `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
