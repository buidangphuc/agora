## ADDED Requirements

### Requirement: The procedures of documents and accounts are gated by their permission at the edge

The gateway SHALL forward `ListKycSubmissions` only with `kyc.view`, `GetKycDocumentUrl` only with `kyc.open_document`, `ReviewKyc` only with `kyc.decide`, `ListUsers` only with `user.view` and `SetUserStatus` only with `user.set_status`. The scope `admin` SHALL open none of them, and the policy map SHALL be the only gate of these procedures. `GetVerificationStatus` SHALL have no gate here, because a user reads the own status with it.

#### Scenario: Document and account edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the five procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/kyc_user_policy_test.go` `TestDocumentAndAccountProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

## MODIFIED Requirements

### Requirement: Admin-only RPCs are gated at the edge

`gateway` SHALL require the scope `admin` on `EngagementService/ResolveDispute`,
`AuditService/QueryAuditLog` and
`AnalyticsQueryService/GetTrackingQualityReport` and
`AnalyticsQueryService/GetRecommendationPerformance` before forwarding, the staff permission `kyc.decide` on `VerificationService/ReviewKyc` and `order.force_cancel` on
`OrderService/ForceFailSaga`. An anonymous caller SHALL receive
`unauthenticated` (HTTP 401). A verified caller without the right of the procedure SHALL receive `permission_denied` (HTTP 403).

#### Scenario: Anonymous call to an admin-only RPC

- **WHEN** an anonymous client calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestRequireProcedureScope`

#### Scenario: Buyer call to an admin-only RPC

- **WHEN** a logged-in buyer calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestRequireProcedureScope`

#### Scenario: Admin may query the audit log

- **WHEN** the seeded admin calls `QueryAuditLog` through the gateway
- **THEN** the request succeeds with an events list
- **VERIFIED BY**: `edge/gateway/internal/edge/audit_test.go` `TestQueryAuditLogPagesForAnAdminAndRefusesABuyer`

#### Scenario: A buyer cannot force-fail their own order

- **WHEN** a buyer calls `ForceFailSaga` through the gateway on their own `Pending` order
- **THEN** the gateway answers HTTP 403 and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_ForceFailSaga_AdminOnly`
