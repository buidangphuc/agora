## MODIFIED Requirements

### Requirement: Logs carry SDK identifiers and omit filter values

The service SHALL log through `logx` (JSON, `service=audit`, principal and trace ids from the request context). A log line SHALL NOT contain the value of an `actor_id`, `target_id` or `action` filter, or any event metadata value. The server SHALL recover a handler panic as `Internal` without stopping the process.

#### Scenario: A query does not log its filter values
- **WHEN** an admin queries with action `secret-action` and target id `secret-target` and the repository fails
- **THEN** the captured log output contains no `secret-action` and no `secret-target`
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryFiltersAreNotLogged`

#### Scenario: A refused query logs no filter values
- **WHEN** a user without the permission `audit.view` queries with action `secret-action`
- **THEN** the call fails with `PermissionDenied` and the captured log output contains no `secret-action`
- **VERIFIED BY**: `audit` `internal/rpc` `TestRefusedQueryLogsNoFilterValues`

#### Scenario: A panicking repository does not kill the process
- **WHEN** the repository panics during an admin query and the next query is made
- **THEN** the first call fails with `Internal` and the second call succeeds
- **VERIFIED BY**: `audit` `internal/rpc` `TestPanicIsRecoveredAsInternal`

### Requirement: WriteAuditEvent is service-only and QueryAuditLog is admin-only through the SDK auth package

`WriteAuditEvent` SHALL call `auth.RequireService(ctx, "audit.write")` as its first statement: no or anonymous principal gets `Unauthenticated`; a user principal (an admin, or a user claiming the scope) and a service principal without `audit.write` get `PermissionDenied`; no event is stored for a refused call. `QueryAuditLog` SHALL call `auth.RequireScopes(ctx, "admin")` as its first statement: no or anonymous principal gets `Unauthenticated`, a principal without the exact permission `audit.view` gets `PermissionDenied`, and the repository is not called. Authorization SHALL precede request validation. The stored `actor_id` SHALL be the request `actor_id` when set, otherwise the calling service id.

#### Scenario: A service with audit.write writes on behalf of a user
- **WHEN** a service principal holding `audit.write` writes an event with `actor_id` `u-1`
- **THEN** the call succeeds and the stored event has actor `u-1`
- **VERIFIED BY**: `audit` `internal/rpc` `TestWriteAuditEventServicePrincipalMayActOnBehalf`

#### Scenario: An anonymous write is refused
- **WHEN** a caller with no principal or the anonymous principal calls `WriteAuditEvent`
- **THEN** the call fails with `Unauthenticated` and nothing is stored
- **VERIFIED BY**: `audit` `internal/rpc` `TestWriteAuditEventRequiresAuthentication`

#### Scenario: A user, an admin or a scopeless service cannot write
- **WHEN** a user, a user holding `audit.view` and `audit.write`, and a service without `audit.write` each call `WriteAuditEvent`
- **THEN** each call fails with `PermissionDenied` and nothing is stored
- **VERIFIED BY**: `audit` `internal/rpc` `TestWriteAuditEventRejectsNonServiceCallers`

#### Scenario: A non-admin cannot query
- **WHEN** a user principal without the permission `audit.view` calls `QueryAuditLog` with any filter
- **THEN** the call fails with `PermissionDenied` and the repository is not called
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryAuditLogAdminOnly`

#### Scenario: An anonymous query is refused
- **WHEN** a caller with no principal calls `QueryAuditLog`
- **THEN** the call fails with `Unauthenticated` and the repository is not called
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryAuditLogUnauthenticated`

#### Scenario: Authorization precedes validation
- **WHEN** a non-admin user queries with `created_after` later than `created_before`
- **THEN** the call fails with `PermissionDenied` and not `InvalidArgument`
- **VERIFIED BY**: `audit` `internal/rpc` `TestQueryAuditLogAuthBeforeValidation`

#### Scenario: The forwarded principal metadata is honoured over the wire
- **WHEN** over a real gRPC connection a bare call, a service call with `audit.write` and an admin call with `audit.view` are made
- **THEN** the bare calls fail with `Unauthenticated`, the service write succeeds and the admin query returns that one event
- **VERIFIED BY**: `audit` `internal/rpc` `TestWireAuthorization`

#### Scenario: Reflection is not served by default
- **WHEN** a client calls server reflection on a server built with default settings
- **THEN** the call fails with `Unimplemented`
- **VERIFIED BY**: `audit` `internal/rpc` `TestReflectionOffByDefault`
