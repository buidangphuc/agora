## ADDED Requirements

### Requirement: DeleteVoucher is gated on promotion.admin at the edge

`gateway` SHALL require the scope `promotion.admin` on `VoucherService/DeleteVoucher` before forwarding and send the call once. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the scope `permission_denied` (HTTP 403), and `promotion` SHALL receive no call.

#### Scenario: Voucher delete edge: The call needs promotion.admin
- **WHEN** a visitor, a token with `admin` only and a token with `promotion.admin` call `DeleteVoucher` through the gateway
- **THEN** the answers are HTTP 401, 403 and 200, and `promotion` receives one call
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_admin_scope_test.go` `TestPromotionAdminProceduresNeedPromotionAdmin`, `TestPromotionAdminProceduresForwardPromotionAdmin`, `TestPromotionAdminProceduresAnonymousUnauthenticated`, `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
