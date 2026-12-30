## MODIFIED Requirements

### Requirement: Filtered queries stay admin only

`QueryAuditLog` SHALL return `Unauthenticated` for a missing or anonymous principal and `PermissionDenied` for any principal without the permission `audit.view`, whatever filters are set. The gateway SHALL keep `QueryAuditLog` admin-gated and `WriteAuditEvent` unrouted, and SHALL forward the new fields unchanged.

#### Scenario: Non-admin cannot query with filters
- **WHEN** a seller (no `audit.view`) queries through the gateway with target_type "order" and target_id "o-1"
- **THEN** the gateway answers HTTP 403 and no event is returned
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/audit_test.go` `TestQueryAuditLogAdminOnlyWithFilters`

#### Scenario: Anonymous caller cannot query with filters
- **WHEN** an anonymous client queries through the gateway with an action filter
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_test.go` `TestQueryAuditLogAnonymousRejectedAtEdge`

#### Scenario: Handler refuses a missing principal with any filter
- **WHEN** a caller with no principal calls the `audit` handler with any filter
- **THEN** the call fails with Unauthenticated and the repository is not called
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryAuditLogUnauthenticated`

#### Scenario: Handler denies a non-admin before reading filters
- **WHEN** a user principal without `audit.view` calls the `audit` handler with any filter
- **THEN** the call fails with PermissionDenied and the repository is not called
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryAuditLogAdminOnly`

#### Scenario: Gateway forwards the new fields unchanged
- **WHEN** an admin request carrying target_id, action, created_after and created_before reaches the gateway forwarder
- **THEN** the upstream client receives a request with the same four values
- **VERIFIED BY**: `gateway` `internal/edge` `TestQueryAuditLogForwardsFilters`

#### Scenario: The admin procedure set is unchanged
- **WHEN** the gateway policy tests run after regeneration
- **THEN** `QueryAuditLog` is in `adminProcedures` and `WriteAuditEvent` is unrouted
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinned`
