## MODIFIED Requirements

### Requirement: The order procedures of staff are gated by their permission at the edge

The gateway SHALL forward `ListOrdersForStaff` only with `order.view`, `ListReturnsForStaff` only with `return.view`, `ForceFailSaga` only with `order.force_cancel`, `ListSellerCodFlags` only with `cod_flag.view`, `ResolveSellerCodFlag` only with `cod_flag.decide` and `CloseCashClaim` only with `return.decide`. The scope `admin` SHALL open none of them. Both lists SHALL be forwarded as reads. Calls that buyers and sellers share SHALL have no gate here; `order` decides.

#### Scenario: Order edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` and `order.admin`, and members with one permission each call the six procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches `order`, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/order_staff_policy_test.go` `TestOrderProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Order edge: Reads are repeated, changes are not
- **WHEN** `order` answers `unavailable` to both lists, the forced cancel, the flag decision and the close of a cash claim
- **THEN** the lists are tried again and the three changes reach `order` once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
