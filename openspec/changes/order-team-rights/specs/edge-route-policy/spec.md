## ADDED Requirements

### Requirement: The order procedures of staff are gated by their permission at the edge

The gateway SHALL forward `ListOrdersForStaff` only with `order.view`, `ListReturnsForStaff` only with `return.view`, `ForceFailSaga` only with `order.force_cancel`, `ListSellerCodFlags` only with `cod_flag.view` and `ResolveSellerCodFlag` only with `cod_flag.decide`. The scope `admin` SHALL open none of them. Both lists SHALL be forwarded as reads. Calls that buyers and sellers share SHALL have no gate here; `order` decides.

#### Scenario: Order edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` and `order.admin`, and members with one permission each call the five procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches `order`, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/order_staff_policy_test.go` `TestOrderProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Order edge: Reads are repeated, changes are not
- **WHEN** `order` answers `unavailable` to both lists, the forced cancel and the flag decision
- **THEN** the lists are tried again and the two changes reach `order` once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

## MODIFIED Requirements

### Requirement: The seller flag queue is routed and gated on admin at the edge

`gateway` SHALL route `OrderService/ListSellerCodFlags` and `OrderService/ResolveSellerCodFlag` to `order` and SHALL require the staff permission
`cod_flag.view` for the list and `cod_flag.decide` for the resolve before forwarding; `admin` opens neither. An anonymous caller SHALL receive `unauthenticated` and a verified caller without the permission `permission_denied`; in both cases
`order` SHALL receive no call. The list SHALL be forwarded as a read and the resolve as a write that is never retried.

#### Scenario: COD claims: Anonymous and seller callers are refused at the edge
- **WHEN** a request without a token and a logged-in seller call both RPCs
- **THEN** the gateway answers HTTP 401 and HTTP 403 and `order` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/cod_flags_test.go` `TestSellerFlagsNeedTheAdminScope`

#### Scenario: COD claims: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains both procedures, with `cod_flag.view` and `cod_flag.decide`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: COD claims: Only the list is retried
- **WHEN** `order` answers `unavailable` to both RPCs
- **THEN** the resolve reached it once and the list once per attempt
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
