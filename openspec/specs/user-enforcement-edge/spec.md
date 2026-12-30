# user-enforcement-edge Specification

## Purpose
The gateway routes AccountAdminService behind the admin scope, and a ban ends the user's access within one minute.

## Requirements

### Requirement: Gateway routes AccountAdminService behind a right of each procedure

`gateway` SHALL register `AccountAdminService` and forward `ListUsers` once through `callRead` and `SetUserStatus` once through `callWrite` (never retried). `ListUsers` SHALL be in `adminProcedures` with `user.view` and `SetUserStatus` with `user.set_status`, so the edge answers anonymous callers `unauthenticated` and callers without the permission, also those with the scope `admin` alone, `permission_denied` before forwarding. This map SHALL be the only gate of the gateway for both.

#### Scenario: User enforcement edge: Admin reaches SetUserStatus
- **WHEN** an admin calls `SetUserStatus` through the gateway
- **THEN** the request is forwarded to `identity` once with the caller's principal and the response is returned unchanged
- **VERIFIED BY**: `gateway` `internal/edge` `TestAccountAdminSetUserStatusForwarded`

#### Scenario: User enforcement edge: Anonymous caller is rejected at the edge
- **WHEN** an anonymous caller calls `ListUsers` or `SetUserStatus`
- **THEN** each call returns `unauthenticated` and `identity` receives 0 requests
- **VERIFIED BY**: `gateway` `internal/edge` `TestAccountAdminAnonymousUnauthenticated`

#### Scenario: User enforcement edge: Seller without admin scope is denied
- **WHEN** a signed-in seller calls `ListUsers` or `SetUserStatus`
- **THEN** each call returns `permission_denied` and `identity` receives 0 requests
- **VERIFIED BY**: `gateway` `internal/edge` `TestAccountAdminNonAdminPermissionDenied`

#### Scenario: User enforcement edge: SetUserStatus is not retried
- **WHEN** `identity` answers `SetUserStatus` with `Unavailable`
- **THEN** the gateway returns `unavailable` after exactly 1 upstream call
- **VERIFIED BY**: `gateway` `internal/edge` `TestAccountAdminSetUserStatusNotRetried`

#### Scenario: User enforcement edge: Admin policy set is pinned
- **WHEN** the policy test compares `adminProcedures` with the expected set
- **THEN** the set additionally contains exactly `AccountAdminServiceListUsersProcedure` and `AccountAdminServiceSetUserStatusProcedure`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinned`

#### Scenario: User enforcement edge: Procedures are covered by the unrouted guard
- **WHEN** the unrouted guard enumerates generated procedures
- **THEN** both `AccountAdminService` procedures are routed and listed, and no procedure of the service is unrouted
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardAccountAdmin`

### Requirement: A ban ends the user's access within one minute

After `SetUserStatus` commits a `restricted`, `suspended` or `banned` status, the user's access tokens SHALL stop working at the gateway and their open SSE streams SHALL end within 60 seconds, through the existing `SessionRevoked` denylist path.

#### Scenario: User enforcement edge: Banned user's token is rejected within a minute
- **WHEN** a logged-in buyer is banned by an admin and the buyer then calls an authenticated RPC with the old access token
- **THEN** within 60 s the call returns `unauthenticated`
- **VERIFIED BY**: e2e `features/admin/user_enforcement.feature` "User enforcement edge: Banned user's token is rejected within a minute"

#### Scenario: User enforcement edge: Banned user's open stream ends
- **WHEN** a buyer holds an open notification SSE stream and an admin bans them
- **THEN** the stream ends within 60 s
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_lifetime_test.go` `TestSSEEndsWithUnauthenticatedWhenSessionRevoked`; `edge/gateway/internal/edge/stream_lifetime_test.go` `TestStreamEndsUnauthenticatedWhenSessionRevoked`; `edge/gateway/internal/edge/stream_lifetime_test.go` `TestStreamOfAnotherSessionIsNotCutByRevocation`; `edge/gateway/internal/revocation/consumer_test.go` `TestConsumerFeedsDenylistFromTopic`
