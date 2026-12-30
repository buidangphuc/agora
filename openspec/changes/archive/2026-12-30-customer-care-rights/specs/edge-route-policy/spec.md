## ADDED Requirements

### Requirement: The dispute procedures of the staff are gated by their permission at the edge

The gateway SHALL forward `ListDisputes` only with `dispute.view` and `ResolveDispute` only with `dispute.decide`. The scope `admin` SHALL open neither.

#### Scenario: Dispute edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the two procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/customer_care_policy_test.go` `TestDisputeProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

## MODIFIED Requirements

### Requirement: Admin-only RPCs are gated at the edge

`gateway` SHALL require the scope `admin` on `VerificationService/ReviewKyc`, `AuditService/QueryAuditLog`, `OrderService/ForceFailSaga` and
`AnalyticsQueryService/GetTrackingQualityReport` and
`AnalyticsQueryService/GetRecommendationPerformance` before forwarding. An anonymous caller SHALL receive
`unauthenticated` (HTTP 401). A verified caller without `admin` SHALL receive `permission_denied` (HTTP 403).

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
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/audit_test.go` `TestQueryAuditLogAdminOnly`, `edge/gateway/internal/edge/audit_test.go` `TestQueryAuditLogForwardsFilters`

#### Scenario: A buyer cannot force-fail their own order

- **WHEN** a buyer calls `ForceFailSaga` through the gateway on their own `Pending` order
- **THEN** the gateway answers HTTP 403 and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_ForceFailSaga_AdminOnly`

### Requirement: Dispute list RPCs are routed and gated at the edge

The gateway SHALL forward `EngagementService.ListOrderDisputes` to `engagement` for signed-in users, SHALL forward `EngagementService.ListDisputes` and list `EngagementServiceListDisputesProcedure` in `adminProcedures` with `dispute.view`, and SHALL pass `return_id` on `CreateDispute` and `ruling` on `ResolveDispute` through unchanged. An anonymous caller SHALL be refused with `unauthenticated` and a verified caller without `dispute.view` with `permission_denied` before any upstream call to an admin procedure.

#### Scenario: Dispute edge: Anonymous ListDisputes is refused
- **WHEN** an anonymous client calls ListDisputes through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesAnonymousUnauthenticated`

#### Scenario: Dispute edge: Non-admin ListDisputes is refused
- **WHEN** a buyer without `dispute.view` calls ListDisputes through the gateway
- **THEN** the gateway returns `permission_denied` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesNonAdminPermissionDenied`

#### Scenario: Dispute edge: Admin ListDisputes is forwarded once
- **WHEN** an admin calls ListDisputes through the gateway and `engagement` returns `Unavailable`
- **THEN** `engagement` receives exactly 1 call and the client gets `unavailable`
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesForwardedOnceNoRetry`

#### Scenario: Dispute edge: ListOrderDisputes carries the caller's principal
- **WHEN** a signed-in buyer calls ListOrderDisputes through the gateway
- **THEN** `engagement` receives 1 call with the buyer's principal and the request's order_id, and the response is returned unchanged
- **VERIFIED BY**: `gateway` `internal/edge` `TestListOrderDisputesForwardsPrincipal`

#### Scenario: Dispute edge: Anonymous ListOrderDisputes is refused
- **WHEN** an anonymous client calls ListOrderDisputes through the gateway
- **THEN** the client gets `unauthenticated`
- **VERIFIED BY**: `gateway` `internal/edge` `TestListOrderDisputesAnonymousUnauthenticated`

#### Scenario: Dispute edge: return_id and ruling pass through
- **WHEN** a buyer calls CreateDispute with return_id "r-1" and an admin calls ResolveDispute with ruling BUYER_FAVOUR through the gateway
- **THEN** `engagement` receives return_id "r-1" in the first call and ruling BUYER_FAVOUR in the second
- **VERIFIED BY**: `gateway` `internal/edge` `TestDisputeFieldsPassThrough`

#### Scenario: Dispute edge: The admin procedure set is pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list equals the set merged before this slice plus `EngagementServiceListDisputesProcedure` and nothing else
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

#### Scenario: Dispute edge: The new RPCs are not left unrouted
- **WHEN** the unrouted guard enumerates EngagementService procedures
- **THEN** `ListOrderDisputes` and `ListDisputes` are routed by the forwarder
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardCoversDisputeLists`
